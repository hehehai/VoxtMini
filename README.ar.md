<div align="center"><a name="readme-top"></a>

<img src="assets/logo.svg" width="118" alt="شعار VoxtMini">

# VoxtMini

إدخال صوتي لنظام macOS يعمل على نماذج محلية: اضغط اختصارًا في أي تطبيق وتحدّث، فيظهر النص عند مؤشر الكتابة.

[English](./README.md) · [简体中文](./README.zh-CN.md) · **العربية** ·&lrm; [الإبلاغ عن المشكلات][github-issues-link]

[![][website-shield]][website-link]
[![][github-release-shield]][github-release-link]
[![][macos-version-shield]][macos-version-link]
[![][license-shield]][license-link]
[![][release-date-shield]][release-date-link]

<img width="1600" height="1037" alt="VoxtMini على جهاز Mac: صفحة السجل، ونتيجة مع تسجيلها وسؤال متابعة" src="docs/images/history.webp" />

</div>

> **ملاحظة:** لا يدعم VoxtMini اللغة العربية حاليًا، لا في واجهة التطبيق ولا في الإدخال الصوتي. الإدخال الصوتي متاح بالإنجليزية والصينية واليابانية.

> [!NOTE]
> يخلف VoxtMini تطبيق Voxt، وهو في المستودع (repository) نفسه: إعادة كتابة بلغة Go تحافظ على سلوك Voxt مع إعدادات أقل. ويستمر Voxt تحت اسم [SGLang Omni Voxt](https://github.com/sgl-project/sglang-omni/tree/main/Voxt)؛ وعند الوسم (tag) `voxt-final` ينتهي تاريخه هنا.

## ✨ تحدّث، ويُكتب ما تقول

**التفريغ النصي (Transcribe): من الكلام إلى نص**

- نص مباشر أثناء حديثك، مع تنقية اختيارية بواسطة نموذج لغوي (حذف كلمات الحشو وإضافة علامات الترقيم)
- كلمة إنهاء اختيارية («over» أو «完毕» أو «以上») توقف التسجيل

<p align="center">
  <img width="720" alt="التفريغ النصي: نافذة التسجيل العائمة وفيها النص المباشر تحت نافذة لتدوين الملاحظات" src="docs/images/transcribe.webp" />
</p>

**الترجمة (Translate): إلى الإنجليزية أو الصينية أو اليابانية**

- ترجم ما تقوله، أو حدّد نصًا واضغط الاختصار

<p align="center">
  <img width="720" alt="الترجمة: نص محدد تُرجم إلى الصينية في بطاقة الإجابة" src="docs/images/translate.webp" />
</p>

**إعادة الصياغة (Rewrite): قل ما تريد**

- حدّد نصًا وقل كيف تريد تعديله («أقصر»، «أكثر رسمية»)، أو اطلب نصًا جديدًا
- اطرح أسئلة متابعة في بطاقة الإجابة (اضغط مفتاح المسافة لبدء سؤال متابعة)

<p align="center">
  <img width="720" alt="إعادة الصياغة: رسالة كُتبت من طلب منطوق، ثم جُعلت أقصر بطلب متابعة" src="docs/images/rewrite.webp" />
</p>

**تحسين التطبيقات (App enhancement)**: مجموعات من التطبيقات والمواقع، لكل مجموعة موجّه (prompt) خاص بها ومفتاح يُضغط بعد إدراج النص (نبرة غير رسمية في المحادثات، ومفتاح Return للإرسال).

**القاموس (Dictionary)**: أسماء ومصطلحات متخصصة يُلتقط نطقها صحيحًا وتُكتب بالطريقة التي تريدها؛ فئات، وعدد مرات الاستخدام، ومصطلحات لكل مجموعة.

**السجل (History)**: كل نتيجة مع تسجيلها (اختياري): شغّلها، أو أعد المحاولة، أو اطرح أسئلة متابعة.

<p align="center">
  <img width="49%" alt="النماذج: نماذج الكلام، المثبّتة أو القابلة للتنزيل، المحلية أو البعيدة" src="docs/images/models.webp" />
  <img width="49%" alt="القاموس: مصطلحات مرتبة حسب الفئة، مع ما يسمعه التعرف على الكلام وعدد مرات استخدام كل منها" src="docs/images/dictionary.webp" />
</p>

تكون نتائج اللغة الصينية دائمًا بالأحرف المبسّطة؛ ولا يُعدَّل النص الياباني أبدًا.

[![][back-to-top]](#readme-top)

## 🧠 النماذج

- **محلي** (الافتراضي): نماذج تعمل على MLX، هي Qwen3-ASR و Whisper للكلام، و Qwen3.5 و Hy-MT2 وغيرها للغة. تُنزَّل عند طلبك، وتُشارَك مع تطبيقات [ActNow](https://actnow.dev) الأخرى.
- **من Apple**:&rlm; Apple Speech و Apple Intelligence (macOS 26)، على جهاز Mac هذا فقط.
- **بعيد** (فقط إن اخترت واحدًا، ولكل ميزة على حدة): OpenAI و Gemini و Anthropic و DeepSeek و Doubao و Alibaba Cloud وغيرها، أو Ollama / LM Studio على جهاز Mac الخاص بك.

التفاصيل: [كيف يعمل VoxtMini](docs/how-it-works.md)&rlm;.

[![][back-to-top]](#readme-top)

## 📦 التنزيل / التثبيت

- [الموقع الرسمي](https://actnow.dev/voxtmini)
- [التنزيل من الموقع الرسمي](https://actnow.dev/download/voxtmini)
- [إصدارات GitHub](https://github.com/hehehai/VoxtMini/releases) (الوسوم `v0.x`؛ أما الوسوم `v1.x` فهي لـ Voxt)

يتطلب جهاز Mac بمعالج Apple silicon ونظام macOS 15 أو أحدث؛ وتكفي ذاكرة &lrm;16 GB بأريحية للنماذج الموصى بها. راجع [CHANGELOG.md](CHANGELOG.md) للاطلاع على ملاحظات الإصدار.

**الاختصارات الافتراضية**: للتفريغ النصي اضغط ضغطة قصيرة على مفتاح Option الأيمن، وللترجمة اضغط Option الأيمن مع Shift، ولإعادة الصياغة اضغط Control مع Option الأيمن.

[![][back-to-top]](#readme-top)

## 🔒 الخصوصية

يبقى الصوت والنص على جهاز Mac الخاص بك ما لم تختر خدمة بعيدة لإحدى الميزات؛ وعندئذٍ لا تُرسل إلى تلك الخدمة سوى بيانات تلك الميزة. تبقى مفاتيح API في سلسلة المفاتيح (Keychain). لا حساب، ولا خادم خاص بـ VoxtMini، ولا تحليلات. لا تُرسل الملاحظات إلى actnow.dev إلا عندما ترسلها من نافذة الملاحظات (**Help → Send Feedback**، [سياسة الخصوصية](https://actnow.dev/legal/privacy))؛ ويمكنك الاطلاع على معلومات التشخيص المرفقة بها وعلى أي تقرير خطأ قبل الإرسال، ولا يحتويان أبدًا على ما قلته أو كتبته. ويمكن أيضًا الإبلاغ عن الأخطاء على GitHub بوصفها مشكلات (issues) عامة.

[![][back-to-top]](#readme-top)

## 🛠 التطوير

[المساهمة](CONTRIBUTING.md) · [التوثيق](docs/README.md) · [البنية المعمارية](docs/architecture.md) · [البناء](docs/development.md)

## الترخيص

الترخيص هو Apache 2.0. انظر [LICENSE](LICENSE) و [NOTICE](NOTICE)&rlm;.

<!-- LINK GROUP: the releases page, not /releases/latest, which is Voxt's v1.15.0 until a VoxtMini release is marked latest. -->

[back-to-top]: https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square
[website-link]: https://actnow.dev/voxtmini
[website-shield]: https://img.shields.io/badge/website-actnow.dev%2Fvoxtmini-0d9384?style=flat-square&labelColor=000000
[github-issues-link]: https://github.com/hehehai/VoxtMini/issues/new/choose
[github-release-link]: https://github.com/hehehai/VoxtMini/releases
[macos-version-link]: https://github.com/hehehai/VoxtMini/releases
[license-link]: ./LICENSE
[release-date-link]: https://github.com/hehehai/VoxtMini/releases
[github-release-shield]: https://img.shields.io/github/v/release/hehehai/VoxtMini?filter=v0.*&label=release&labelColor=000000&color=3fb950&style=flat-square&logo=github&logoColor=white
[macos-version-shield]: https://img.shields.io/badge/macOS-15.0%2B-58a6ff?style=flat-square&labelColor=000000&logo=apple&logoColor=white
[license-shield]: https://img.shields.io/badge/License-Apache%202.0-58a6ff.svg?style=flat-square&labelColor=000000&logo=apache&logoColor=white
[release-date-shield]: https://img.shields.io/github/release-date/hehehai/VoxtMini?style=flat-square&labelColor=000000&color=58a6ff&logo=github&logoColor=white
