package procio

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/logs"
)

// Process owns one child's pipes. Its supervisor owns the protocol,
// outstanding calls and exit policy.
type Process struct {
	child   *os.Process
	stdin   io.WriteCloser
	writeMu sync.Mutex
	Tail    *Tail
}

type Config struct {
	Bin            string
	Env            []string
	LogDir, Source string
	Log            func(core.LogEntry)
	MaxLine        int
}

// Start starts the child and both readers. Handle must consume the line
// before returning. End runs after both readers finish and Wait returns.
func (p *Process) Start(cfg Config, handle func([]byte), end func(error)) error {
	cmd := exec.Command(cfg.Bin)
	cmd.Dir = filepath.Dir(cfg.Bin)
	cmd.Env = append(os.Environ(), cfg.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", cfg.Bin, err)
	}
	p.child, p.stdin, p.Tail = cmd.Process, stdin, NewTail(40)
	var logFile *logs.CappedFile
	if cfg.LogDir != "" {
		logFile = logs.OpenCapped(filepath.Join(cfg.LogDir, cfg.Source+".log"), 0)
	}
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			p.Tail.Add(line)
			logFile.Println(logs.Redact(line)) // nil: no file; redact as the log ring does
			if cfg.Log != nil && strings.TrimSpace(line) != "" {
				cfg.Log(core.LogEntry{Time: time.Now(), Level: StderrLevel(line), Source: cfg.Source, Message: line})
			}
		}
	}()
	go func() {
		r := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, err := ReadLine(r, cfg.MaxLine)
			if len(line) > 0 {
				handle(line)
			}
			if err != nil {
				if err != io.EOF {
					p.Tail.Add("stdout: " + err.Error())
				}
				io.Copy(io.Discard, r) // drain, so the process is not blocked writing
				break
			}
		}
		<-stderrDone
		err := cmd.Wait()
		logFile.Close()
		end(err)
	}()
	return nil
}

func (p *Process) PID() int    { return p.child.Pid }
func (p *Process) Kill()       { p.child.Kill() }
func (p *Process) CloseInput() { p.stdin.Close() }

// WriteLine serializes concurrent requests on stdin.
func (p *Process) WriteLine(line []byte) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err := p.stdin.Write(line)
	return err
}
