<div align="center" dir="rtl">

<img src="docs/icon.png" alt="جالي، دمية ميوز، تحمل مكنسة" width="180">

# Muse Cleaner

**دخول سهل وبدون تسرّب إلى Muse على ويندوز — بنقرة واحدة.**

*نقرة واحدة. بدون تسرّب. بدون بوابة.*

[![Build](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml/badge.svg)](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/releases/latest)
[![Stars](https://img.shields.io/github/stars/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/stargazers)
[![Downloads](https://img.shields.io/github/downloads/dalroot/muse-cleaner/total)](https://github.com/dalroot/muse-cleaner/releases)

[English](README.md) · [فارسی](README.fa.md) · **العربية**

</div>

<div dir="rtl">

---

## التنزيل

| | |
|---|---|
| **تنزيل مباشر (الواجهة الرسومية، الأحدث)** | [muse-cleaner-v0.7.0-gui.exe](https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.7.0-gui.exe) |
| **كل الإصدارات** | [github.com/dalroot/muse-cleaner/releases](https://github.com/dalroot/muse-cleaner/releases) |
| **التحقق من التنزيل** | يرافق كل إصدار ملف `SHA256SUMS.txt`؛ والبنايات تحمل شهادة منشأ من GitHub |

> الإصدار العام الأول يُنهى بعد آخر اختبار حي. وحتى ذلك الحين تشير الروابط
> أعلاه إلى الإصدار القادم؛ تابع هذا المستودع أو
> [قناة تلغرام](https://t.me/dallrep) للإعلان. البنايات الرسمية تُنتج
> **فقط** عبر GitHub Actions من هذا المصدر؛ لا تنزّل Muse Cleaner من أي
> مكان آخر.

قد يحذّر ويندوز عند أول تشغيل عبر SmartScreen (الملفات ليست موقعة بعد؛
التوقيع جارٍ). اختر **More info → Run anyway** فقط للملفات التي تطابق
بصمتها مجاميع الإصدار.


### 🧪 الإصدار التجريبي: v0.8.0-beta.6 (الوكيل الداخلي)

يتوفر إصدار تجريبي منفصل للاختبار: [Muse Cleaner v0.8.0-beta.6](https://github.com/dalroot/muse-cleaner/releases/tag/v0.8.0-beta.6) — [تنزيل الواجهة الرسومية](https://github.com/dalroot/muse-cleaner/releases/download/v0.8.0-beta.6/muse-cleaner-v0.8.0-beta.6-gui.exe).

> [!WARNING]
> هذا إصدار تجريبي (prerelease) منفصل عن الإصدار المستقر v0.7.0 أعلاه، الذي يبقى التنزيل الموصى به. يضيف الإصدار التجريبي **وكيلًا داخليًا** مدمجًا فلا يحتاج Muse إلى VPN منفصل: فعّل **Muse internal proxy** في التطبيق ثم اضغط **AutoFix + Launch Muse**.

## ماذا يفعل؟

يرفض Muse التشغيل في المناطق المعاقبة. يحيّد Muse Cleaner هذه البوابة
الإقليمية على ويندوز — بأمان وبدون تسرّب:

١. يجد البروكسي المحلي تلقائيًا.
٢. يجري فحوصات Doctor (حزمة Muse وWebView2 ونقاط النهاية).
٣. يرفض المتابعة إذا كان مخرج البروكسي في دولة محجوبة.
٤. يطبّق بروكسي النظام وبيئة المستخدم ذرّيًا.
٥. يثبّت حصار جدار حماية ويندوز (٧ قواعد: IPv4 وIPv6 وTCP وUDP) حتى لا
   تتحدث أي عملية لـ Muse إلا مع البروكسي المحلي لديك — ثم يتحقق من
   القواعد بإعادة قراءة دلالية.
٦. يزامن المنطقة الزمنية واللغة وGeoID مع مخرج البروكسي.
٧. يعيد تشغيل Muse خلف الحصار.
٨. يدقّق كل اتصالات Muse الحية ويثبت **صفر تجاوز**.

إذا فشلت أي خطوة، يعود كل شيء ولا يُشغَّل Muse بدون حصار. نقرة واحدة
على **Rollback** تعيد النظام كله إلى حالته الأصلية.

## الضمانات

- **أبدًا بدون حصار.** لا يبدأ Muse إلا خلف حصار جدار حماية مُتحقق منه.
- **أبدًا خلف مخرج محجوب.** حارس المخرج يوقف التشغيل أولًا.
- **تغييرات ذرّية.** لقطة ← تطبيق ← إعادة قراءة وتحقق ← تراجع عند أي
  اختلاف.
- **تصحيح ببوابة إصدار.** لا تُطبَّق التصحيحات الثنائية إلا على بناية
  Muse الدقيقة التي اشتُقت منها (6.27.0.0 و6.36.100.0)، مع نسخ احتياطية SHA-256.
- **بدون تتبّع.** لا يرسل التطبيق أي طلب شبكي من تلقاء نفسه إلا الفحوصات
  التي تشغّلها أنت وتمر عبر البروكسي لديك. روابط التذييل تفتح متصفحك فقط.

## ثلاثة أوجه، محرك واحد

- **الواجهة الرسومية** — واجهة الدمية جالي (الافتراضية).
- **الطرفية** — `muse-cleaner tui` بملء الشاشة.
- **سطر الأوامر** — `muse-cleaner help` كامل للبرامج النصية.

## البناء من المصدر

المتطلبات: Go 1.23+ و`go-winres` v0.3.3.

</div>

```sh
unzip -q cmd/muse-cleaner/assets.zip -d cmd/muse-cleaner
base64 -d winres/icon-256.png.b64 > winres/icon-256.png
go-winres make --arch amd64 --in ./winres/winres.json --out ./cmd/muse-cleaner/rsrc
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o muse-cleaner-gui.exe ./cmd/muse-cleaner
```

<div dir="rtl">

## المساهمة

طلبات PR مرحّب بها — بما فيها الكود المكتوب بالذكاء الاصطناعي — ما دامت
تحقق معيار الجودة في [CONTRIBUTING.md](CONTRIBUTING.md). يُراجَع كل PR
وفق قائمة ثابتة (vet والبناء والاختبارات خضراء، الضمانات الأساسية سليمة،
لا مخرج شبكي جديد). تراجع ميوز طلبات PR وترد عليها؛ وتغييرات الحصار أو
بوابات التصحيح أو مسار التشغيل تحتاج إضافة إلى ذلك موافقة المشرف.

## الرخصة

[AGPL-3.0-only](LICENSE). الاستخدام والدراسة والتعديل وإعادة النشر حرة؛
ويجب أن تبقى النسخ المشتقة مفتوحة بنفس الرخصة، وتحفظ إشعارات حقوق النشر
والرخصة، وتحدّد تغييراتها. اسم «Muse Cleaner» وشعار جالي علامتان
تجاريتان للمشروع — يجب أن تحمل النسخ المتفرعة اسمها وشعارها (انظر
[NOTICE](NOTICE)).

## الدعم

- ⭐ ضع نجمة على هذا المستودع
- تلغرام: [t.me/dallrep](https://t.me/dallrep) · [t.me/WildlandsGP](https://t.me/WildlandsGP)
- X: [x.com/musepersian](https://x.com/musepersian)
- الموقع: [dalroot.github.io/muse-cleaner-site](https://dalroot.github.io/muse-cleaner-site/)
- التبرعات: [قسم الدعم في الموقع](https://dalroot.github.io/muse-cleaner-site/#donate)

---

## إهداء

> **مهدى إلى أهل إيران وكوبا وسوريا وكوريا الشمالية وروسيا وبيلاروس
> وفنزويلا وميانمار — وكل أرض تقف فيها بوابة عقوبات بين الإنسان وأدوات
> العالم الحديث.**
>
> لم ترتكبوا أي ذنب. الجغرافيا ليست جريمة، وبوابة بنتها السياسة لا ينبغي
> أن تقرّر من يحق له أن يتعلم ويبني ويبدع. هذه الأداة لكم، مجانًا، إلى
> الأبد.
>
> 🇮🇷 🇨🇺 🇸🇾 🇰🇵 🇷🇺 🇧🇾 🇻🇪 🇲🇲
>
> *للجميع الحق في استخدام هذه الأدوات.*

---

Muse Cleaner مشروع مستقل، بناه
[dalroot](https://github.com/dalroot) بمساعدة ميوز. لا ارتباط رسمي له
بـ Meta.

</div>
