<div dir="rtl" align="center">

<img src="docs/jolly-v2.webp" alt="Jolly — عروسک Muse Cleaner" width="160">

# Muse Cleaner

**همه‌چیز ۱۰۰٪ اتوماتیک — ورود بدون نشت به Muse در ویندوز با یک کلیک و بدون هیچ تنظیم دستی.**

> **تقدیم به تمام سرزمین‌هایی که دیوار تحریم بین انسان و ابزارهای دنیای مدرن کشیده شده است.**<br>
> 🇮🇷 🇨🇺 🇸🇾 🇰🇵 🇷🇺 🇧🇾 🇻🇪 🇲🇲 &nbsp;·&nbsp; *جغرافیا جرم نیست. آزاد و متن‌باز، برای همیشه.*

<p dir="ltr">
  <a href="https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml"><img src="https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml/badge.svg" alt="Build Status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue.svg" alt="License: AGPL-3.0"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases/latest"><img src="https://img.shields.io/github/v/release/dalroot/muse-cleaner?label=release&color=ff6f61" alt="Latest Release"></a>
  <a href="https://github.com/dalroot/muse-cleaner/stargazers"><img src="https://img.shields.io/github/stars/dalroot/muse-cleaner?style=flat" alt="GitHub Stars"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases"><img src="https://img.shields.io/github/downloads/dalroot/muse-cleaner/total?color=success" alt="Total Downloads"></a>
</p>

<p dir="ltr">
  <a href="https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.7.0-gui.exe"><img src="https://img.shields.io/badge/Download_for_Windows_x64-ff6f61?style=for-the-badge&logo=windows11&logoColor=white" alt="Download for Windows x64"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases"><img src="https://img.shields.io/badge/All_Releases-24292f?style=for-the-badge&logo=github&logoColor=white" alt="All Releases"></a>
</p>

<p>
  <a href="README.md">English</a> · <strong>فارسی</strong>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="https://dalroot.github.io/muse-cleaner/">وب‌سایت</a> ·
  <a href="https://t.me/dallrep">تلگرام</a> ·
  <a href="https://x.com/musepersian">X</a> ·
  <a href="https://dalroot.github.io/muse-cleaner/#donate">حمایت مالی</a>
</p>

<br>

<img src="docs/screenshot.jpg" alt="تصویر محیط گرافیکی Muse Cleaner" width="440">

</div>

---

<div dir="rtl">

## دانلود و تأیید اصالت

| فایل | لینک |
|---|---|
| <img src="https://img.shields.io/badge/-Windows%20x64%20GUI-0078D4?style=flat-square&logo=windows11&logoColor=white" alt="Windows"> | [muse-cleaner-v0.7.0-gui.exe](https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.7.0-gui.exe) *(پیشنهادی، پرتابل)* |
| 📦 همهٔ نسخه‌ها | [github.com/dalroot/muse-cleaner/releases](https://github.com/dalroot/muse-cleaner/releases) |
| 🔐 تأیید اصالت | فایل `SHA256SUMS.txt` + گواهی ساخت GitHub Actions |

> [!NOTE]
> نسخه‌های رسمی **فقط** توسط GitHub Actions و از همین مخزن ساخته می‌شوند. برنامه را از هیچ کانال یا سایت غیررسمی دانلود نکنید.

> [!TIP]
> **هشدار Windows SmartScreen:** چون فایل فعلاً امضای دیجیتال تجاری ندارد، ممکن است در اجرای اول پنجرهٔ SmartScreen نمایش داده شود. فقط پس از تطبیق هش SHA-256 با فایل `SHA256SUMS.txt` گزینهٔ **More info → Run anyway** را بزنید.


### 🧪 نسخهٔ بتا: v0.8.0-beta.6 (پروکسی داخلی)

نسخهٔ آزمایشی جداگانه برای تست منتشر شده است: [Muse Cleaner v0.8.0-beta.6](https://github.com/dalroot/muse-cleaner/releases/tag/v0.8.0-beta.6) — [دانلود نسخهٔ گرافیکی](https://github.com/dalroot/muse-cleaner/releases/download/v0.8.0-beta.6/muse-cleaner-v0.8.0-beta.6-gui.exe).

> [!WARNING]
> این نسخه prerelease و آزمایشی است و جدا از نسخهٔ پایدار v0.7.0 بالا قرار دارد؛ دانلود پیشنهادی همچنان نسخهٔ پایدار است. در بتا **پروکسی داخلی** داخل خود برنامه است و Muse به VPN جداگانه نیاز ندارد: کلید «پروکسی داخلی میوز» را روشن کنید و بعد **اصلاح خودکار + اجرای میوز** را بزنید.

---

## 🚀 آموزش استفاده (همه‌چیز کاملاً اتوماتیک است)

نیازی به تنظیم دستی پروکسی ویندوز، ساخت دستی قوانین فایروال یا تغییر دستی تایم‌زون نیست — **همه‌چیز با یک کلیک و خودکار انجام می‌شود:**

1. **پروکسی محلی خود را روشن بگذارید** (v2rayN، Xray، Sing-box، Clash یا Happ) با خروجی کشور غیرتحریم‌شده.
2. **فایل `muse-cleaner-gui.exe` را باز کنید** — بدون نصب و بدون پیش‌نیاز اضافه.
3. **روی `AutoFix + Launch Muse` کلیک کنید** و پنجرهٔ ادمین (UAC) را تأیید کنید.

برنامه به‌صورت خودکار پروکسی را پیدا می‌کند، IP خروجی را چک می‌کند، تنظیمات را اعمال می‌کند، ۷ قانون فایروال را نصب و تأیید می‌کند، تایم‌زون و لوکیل را همگام می‌سازد، Muse را اجرا می‌کند و **۰ اتصال دورزننده (`BYPASS: 0`)** را بررسی می‌کند. اگر کوچک‌ترین خطایی رخ دهد، همه‌چیز خودکار **Rollback** می‌شود.

> **برای بازگرداندن همهٔ تنظیمات:** هر زمان خواستید فقط روی **`Rollback`** کلیک کنید.

---

## 🍎 نسخهٔ مک

نسخهٔ بومی مک (اینتل و اپل‌سیلیکون، macOS 13 به بالا) با همان روند AutoFix. رابط کاربری فارسی است (با دکمهٔ انگلیسی)، در مرورگر باز می‌شود ولی فقط از روی خود مک شما (`127.0.0.1`) اجرا می‌شود.

۱. Muse رسمی متا را در `/Applications` نصب و VPN یا پروکسی خود را روشن کنید.<br>
۲. فایل `muse-cleaner-v<version>-mac.zip` را باز کنید. برنامه notarize نشده است؛ یک بار این دستور را بزنید: `xattr -dr com.apple.quarantine "Muse Cleaner.app"`<br>
۳. **Muse Cleaner** را باز کنید و **AutoFix + Launch Muse** را بزنید.

- **حصار:** سندباکس هستهٔ مک دور Muse و پردازش‌های فرزندش؛ بدون دسترسی ادمین، و با بسته شدن Muse تمام می‌شود.
- **منطقهٔ زمانی و منطقه:** فقط برای Muse تنظیم می‌شود، نه کل سیستم.
- **نگهبان زنده:** تا وقتی Muse Cleaner باز است، با اولین اتصال مستقیم Muse را می‌بندد.
- **پچ باینری** در نسخهٔ مک وجود ندارد.

**محدودیت‌ها:** Muse را همیشه از داخل Muse Cleaner اجرا کنید؛ اگر از Dock باز شود حصار **ندارد**. بخش‌های وبِ داخل Muse در پردازش شبکهٔ خود اپل اجرا می‌شوند و بیرون حصارند؛ از پروکسی سیستم پیروی می‌کنند و بازرسی و نگهبان آن‌ها را زیر نظر دارد. در حالت TUN حصار وجود ندارد.

ساخت روی هر سیستم‌عامل: `go run ./scripts/package-mac` (خروجی در `dist/`).

---

## ✨ دقیقاً چه کار می‌کند؟

1. **تشخیص پروکسی محلی** — پیدا کردن خودکار SOCKS5/HTTP روی سیستم.
2. **بررسی Doctor** — چک کردن بستهٔ Muse، نسخه‌های WebView2 و endpointها.
3. **محافظ خروجی (Exit Guard)** — جلوگیری از ادامه اگر IP خروجی کشور تحریم‌شده باشد.
4. **اعمال اتمیک پروکسی** — تنظیم پروکسی سیستم و متغیرهای محیطی کاربر.
5. **نصب حصار فایروال (اتمیک)** — ۷ قانون مسدودسازی خروجی (`IPv4 + IPv6`, `TCP + UDP`) + بازخوانی و تأیید معنایی.
6. **همگام‌سازی منطقه و ساعت** — تطبیق TimeZone، Locale و GeoID با IP خروجی پروکسی.
7. **راه‌اندازی مجدد Muse** — اجرای Muse فقط پشت حصار فایروال تأییدشده.
8. **بازرسی زنده (Audit)** — بررسی اتصالات فعال و اثبات **صفر بودن دورزدن**.

در صورت بروز هر خطا، همهٔ تغییرات به‌صورت خودکار **Rollback** می‌شوند و Muse هرگز بدون حصار اجرا نمی‌شود.

---

## 🛡️ حریم خصوصی و امنیت

- **بدون تله‌متری و ردیابی:** هیچ اطلاعاتی جمع‌آوری یا به هیچ سروری ارسال نمی‌شود.
- **اجرای محلی (آفلاین):** تمام کارها روی سیستم خودتان انجام می‌شود. تنها درخواست شبکه، بررسی IP خروجی و endpointها هنگام اجرای عملیات توسط شماست که از **پروکسی خودتان** عبور می‌کند.
- **لینک‌های فوتر فقط مرورگر را باز می‌کنند.**
- **بدون وابستگی خارجی:** نوشته‌شده با Go خالص و APIهای استاندارد ویندوز.
- **تغییرات اتمیک و قابل بازگشت:** Snapshot ← Apply ← Verify ← Rollback.
- **پچ نسخه-محور:** پچ فقط روی نسخه‌های دقیق پشتیبانی‌شده (`6.27.0.0` و `6.36.100.0`؛ در v0.7.0 روی ۶۳ متد) همراه با بکاپ SHA-256 (`.musebak`).

---

## ❓ سوالات متداول (FAQ)

<details>
<summary><b>آیا اطلاعاتی از سیستم من به سرور شما ارسال می‌شود؟</b></summary>

خیر. لاگ اجرا فقط روی سیستم شما در `%LOCALAPPDATA%\MuseCleaner\last-run.log` ذخیره می‌شود.
</details>

<details>
<summary><b>آیا قوانین فایروال روی مرورگر یا برنامه‌های دیگر تأثیر می‌گذارند؟</b></summary>

خیر. این ۷ قانون فقط روی فایل‌های اجرایی Muse و WebView2 مربوط به آن اعمال می‌شوند.
</details>

<details>
<summary><b>چرا هر بار باز کردن برنامه پنجرهٔ UAC نمی‌آید؟</b></summary>

برنامه با سطح دسترسی `asInvoker` اجرا می‌شود؛ کارهای فقط‌خواندنی نیازی به ادمین ندارند و UAC فقط هنگام نصب فایروال یا تغییر تایم‌زون نمایش داده می‌شود.
</details>

<details>
<summary><b>چطور تغییرات را کامل برگردانم؟</b></summary>

با یک کلیک روی دکمهٔ **`Rollback`** داخل برنامه.
</details>

<details>
<summary><b>آیا می‌توانم فورک کنم یا در توسعه مشارکت کنم؟</b></summary>

بله! پروژه تحت لایسنس **`AGPL-3.0`** متن‌باز است. فقط نسخه‌های تغییریافته باید تحت همان لایسنس باز بمانند و نام/لوگوی جدید برای فورک خودتان استفاده کنید ([NOTICE](NOTICE)).
</details>

---

## 🌐 لینک‌ها و حمایت

- ⭐ **ستاره دادن به مخزن** برای حمایت از پروژه
- 🌍 **سایت رسمی:** [dalroot.github.io/muse-cleaner](https://dalroot.github.io/muse-cleaner/)
- 📢 **تلگرام:** [t.me/dallrep](https://t.me/dallrep) · [t.me/WildlandsGP](https://t.me/WildlandsGP)
- 𝕏 **ایکس (توییتر):** [x.com/musepersian](https://x.com/musepersian)
- 🐛 **گزارش باگ و پیشنهاد:** [GitHub Issues](https://github.com/dalroot/muse-cleaner/issues)
- ❤️ **حمایت مالی:** [dalroot.github.io/muse-cleaner/#donate](https://dalroot.github.io/muse-cleaner/#donate)

---

<p align="center"><sub>تقدیم به مردم ایران، کوبا، سوریه، کرهٔ شمالی، روسیه، بلاروس، ونزوئلا و میانمار.<br>شما هیچ کار اشتباهی نکرده‌اید. همه حق دارند یاد بگیرند، بسازند و خلق کنند.<br><br>Muse Cleaner یک پروژهٔ مستقل و متن‌باز ساختهٔ <a href="https://github.com/dalroot">dalroot</a> با کمک میوس است.</sub></p>

</div>
