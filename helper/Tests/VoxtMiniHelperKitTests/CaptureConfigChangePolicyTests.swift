@testable import VoxtMiniHelperKit
import XCTest

final class CaptureConfigChangePolicyTests: XCTestCase {
    func testShouldSetCurrentDeviceSkipsDefault() {
        // Requesting the default input never needs CurrentDevice.
        XCTAssertFalse(CaptureConfigChangePolicy.shouldSetCurrentDevice(requestedUID: nil, resolvedDevice: 42, defaultDevice: 42))
        XCTAssertFalse(CaptureConfigChangePolicy.shouldSetCurrentDevice(requestedUID: nil, resolvedDevice: 42, defaultDevice: 99))

        // Requesting an explicit UID that already resolves to the system default skips CurrentDevice.
        XCTAssertFalse(CaptureConfigChangePolicy.shouldSetCurrentDevice(requestedUID: "BuiltInMic", resolvedDevice: 42, defaultDevice: 42))

        // Requesting an explicit UID that differs from the system default sets CurrentDevice.
        XCTAssertTrue(CaptureConfigChangePolicy.shouldSetCurrentDevice(requestedUID: "USBMic", resolvedDevice: 77, defaultDevice: 42))
        XCTAssertTrue(CaptureConfigChangePolicy.shouldSetCurrentDevice(requestedUID: "USBMic", resolvedDevice: 77, defaultDevice: 0))
    }

    func testConfigurationChangeReconfiguresInPlaceThenFallsBackAndAborts() {
        var policy = CaptureConfigChangePolicy(maxZeroFrameChanges: 3)

        // First 3 zero-frame config changes reconfigure the same engine in place.
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.zeroFrameChanges, 1)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.zeroFrameChanges, 2)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.zeroFrameChanges, 3)

        // 4th zero-frame change on explicit device falls back once to default.
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .fallbackToDefault)
        XCTAssertTrue(policy.fellBackToDefault)
        XCTAssertEqual(policy.zeroFrameChanges, 0)

        // Even if the fallback default engine also storms config changes with 0 frames,
        // it is bounded and aborts instead of looping.
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .abortNoAudio)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .abortNoAudio)
    }

    func testConfigurationChangeOnDefaultAbortsAfterLimit() {
        var policy = CaptureConfigChangePolicy(maxZeroFrameChanges: 3)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: true), .abortNoAudio)
    }

    func testAudioCallbackResetsZeroFrameCounter() {
        var policy = CaptureConfigChangePolicy(maxZeroFrameChanges: 3)

        // Initial explicit-device startup config changes.
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
        XCTAssertEqual(policy.zeroFrameChanges, 3)

        // Real audio arrives -> counter resets.
        policy.recordAudioCallback()
        XCTAssertEqual(policy.zeroFrameChanges, 0)

        // Later format changes during the same recording still recover in place.
        for _ in 0 ..< 5 {
            XCTAssertEqual(policy.onConfigurationChange(deviceAlive: true, usingDefault: false), .reconfigureInPlace)
            policy.recordAudioCallback()
        }
        XCTAssertFalse(policy.fellBackToDefault)
    }

    func testDeadDeviceActions() {
        var policy = CaptureConfigChangePolicy()
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: false, usingDefault: true), .restartDeviceLost)
        XCTAssertEqual(policy.onConfigurationChange(deviceAlive: false, usingDefault: false), .endDeviceLost)
        XCTAssertEqual(policy.zeroFrameChanges, 0)
    }

    func testInPlaceReconfigureFailureIsBounded() {
        var explicit = CaptureConfigChangePolicy()
        // Explicit device failure falls back once to default.
        XCTAssertEqual(explicit.onInPlaceReconfigureFailure(usingDefault: false), .restart(toDefault: true))
        XCTAssertTrue(explicit.fellBackToDefault)
        // After falling back, default engine gets at most 1 rebuild on failure, then aborts.
        XCTAssertEqual(explicit.onInPlaceReconfigureFailure(usingDefault: true), .restart(toDefault: true))
        XCTAssertEqual(explicit.onInPlaceReconfigureFailure(usingDefault: true), .abortNoAudio)

        // Receiving audio resets the failure rebuild budget for later format changes.
        explicit.recordAudioCallback()
        XCTAssertEqual(explicit.onInPlaceReconfigureFailure(usingDefault: true), .restart(toDefault: true))
        XCTAssertEqual(explicit.onInPlaceReconfigureFailure(usingDefault: true), .abortNoAudio)
    }
}
