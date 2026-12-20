<div align="center" dir="rtl">

<img src="docs/icon.png" alt="جالی، عروسک میوز، با جارو" width="180">

# Muse Cleaner

**ورود آسان و بدون نشت به Muse در ویندوز — با یک کلیک.**

*یک کلیک. بدون نشت. بدون گیت.*

[![Build](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml/badge.svg)](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/releases/latest)
[![Stars](https://img.shields.io/github/stars/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/stargazers)
[![Downloads](https://img.shields.io/github/downloads/dalroot/muse-cleaner/total)](https://github.com/dalroot/muse-cleaner/releases)

[English](README.md) · **فارسی** · [العربية](README.ar.md)

</div>

<div dir="rtl">

---

## دانلود

| | |
|---|---|
| **دانلود مستقیم (رابط گرافیکی، آخرین نسخه)** | [muse-cleaner-v0.6.4-gui.exe](https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.6.4-gui.exe) |
| **همهٔ ریلیزها** | [github.com/dalroot/muse-cleaner/releases](https://github.com/dalroot/muse-cleaner/releases) |
| **راستی‌آزمایی دانلود** | فایل `SHA256SUMS.txt` همراه هر ریلیز است؛ بیلدها گواهی منشأ گیت‌هاب دارند |

> اولین ریلیز عمومی بعد از آخرین تست زنده نهایی می‌شود. تا آن روز لینک‌های
> بالا به ریلیز در راه اشاره می‌کنند؛ این ریپو یا
> [کانال تلگرام](https://t.me/dallrep) را دنبال کن. بیلدهای رسمی فقط از
> GitHub Actions همین سورس ساخته می‌شوند؛ Muse Cleaner را از هیچ جای
> دیگری دانلود نکن.

ویندوز ممکن است در اجرای اول هشدار SmartScreen بدهد (باینری‌ها هنوز امضای
کد ندارند؛ امضا در حال انجام است). گزینهٔ **More info → Run anyway** را فقط
برای فایل‌هایی بزن که هششان با مجموع‌های ریلیز یکی است.

## چه کار می‌کند؟

Muse در مناطق تحریم‌شده از اجرا سر باز می‌زند. Muse Cleaner همین گیت
منطقه‌ای را در ویندوز بی‌اثر می‌کند — امن و بدون نشت:

۱. پروکسی محلی را خودش پیدا می‌کند.
۲. بررسی Doctor را اجرا می‌کند (بستهٔ Muse، WebView2، نقطه‌های پایانی).
۳. اگر خروجی پروکسی کشور مسدود باشد، قبل از هر تغییری متوقف می‌شود.
۴. پروکسی سیستم و محیط کاربر را اتمیک اعمال می‌کند.
۵. حصار فایروال ویندوز را نصب می‌کند (۷ قانون: IPv4 و IPv6 و TCP و UDP) تا
   هر فرایند Muse فقط با پروکسی محلی تو حرف بزند — و بعد قوانین را با
   بازخوانی معنایی تأیید می‌کند.
۶. منطقهٔ زمانی، لوکیل و GeoID را با خروجی پروکسی یکی می‌کند.
۷. Muse را پشت حصار دوباره اجرا می‌کند.
۸. همهٔ اتصال‌های زندهٔ Muse را ممیزی می‌کند و **صفر دورزدن** را ثابت
   می‌کند.

اگر هر مرحله خطا بدهد، همه‌چیز برمی‌گردد و Muse بدون حصار اجرا
**نمی‌شود**. یک کلیک روی **Rollback** کل سیستم را به حالت اول برمی‌گرداند.

## تضمین‌ها

- **هرگز بدون حصار.** Muse فقط پشت حصار فایروال تأییدشده اجرا می‌شود.
- **هرگز پشت خروجی مسدود.** نگهبان خروجی اول از همه اجرا را متوقف می‌کند.
- **تغییرات اتمیک.** عکس لحظه‌ای ← اعمال ← بازخوانی و تأیید ← بازگشت در
  هر ناهماهنگی.
- **پچ با دروازهٔ نسخه.** پچ‌های باینری فقط روی همان بیلد دقیقی از Muse
  اعمال می‌شوند که از آن مشتق شده‌اند (6.27.0.0)، با پشتیبان SHA-256.
- **بدون ردیابی.** برنامه هیچ درخواست شبکه‌ای از خودش نمی‌فرستد جز
  بررسی‌هایی که تو اجرا می‌کنی و از پروکسی‌ات می‌گذرند. لینک‌های فوتر فقط
  مرورگرت را باز می‌کنند.

## سه چهره، یک موتور

- **رابط گرافیکی** — رابط عروسک جالی (پیش‌فرض).
- **ترمینال** — `muse-cleaner tui`، تمام‌صفحه.
- **خط فرمان** — `muse-cleaner help`، کامل برای اسکریپت‌ها.

## ساخت از سورس

نیازها: Go 1.23+ و `go-winres` v0.3.3.

</div>

```sh
unzip -q cmd/muse-cleaner/assets.zip -d cmd/muse-cleaner
base64 -d winres/icon-256.png.b64 > winres/icon-256.png
go-winres make --arch amd64 --in ./winres/winres.json --out ./cmd/muse-cleaner/rsrc
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o muse-cleaner-gui.exe ./cmd/muse-cleaner
```

<div dir="rtl">

## مشارکت

درخواست‌های PR پذیرفته می‌شوند — حتی با کد نوشتهٔ هوش مصنوعی — به شرط
رعایت معیار کیفی [CONTRIBUTING.md](CONTRIBUTING.md). هر PR با چک‌لیست ثابت
بررسی می‌شود (وت و بیلد و تست سبز، تضمین‌های هسته سالم، هیچ خروجی شبکهٔ
تازه‌ای نباشد). میوز روی PRها پاسخ می‌دهد و ری‌ویو می‌کند؛ تغییرات حصار،
دروازه‌های پچر یا مسیر اجرا علاوه بر آن تأیید نگه‌دارنده را می‌خواهد.

## لایسنس

[AGPL-3.0-only](LICENSE). استفاده، مطالعه، تغییر و بازنشر آزاد است؛
نسخه‌های مشتق باید با همان لایسنس باز بمانند، اطلاعیه‌های کپی‌رایت و
لایسنس را نگه دارند و تغییراتشان را مشخص کنند. نام «Muse Cleaner» و
لوگوی جالی علامت تجاری پروژه‌اند — فورک‌ها باید نام و لوگوی خودشان را
داشته باشند (به [NOTICE](NOTICE) نگاه کن).

## حمایت

- ⭐ به این ریپو ستاره بده
- تلگرام: [t.me/dallrep](https://t.me/dallrep) · [t.me/WildlandsGP](https://t.me/WildlandsGP)
- ایکس: [x.com/musepersian](https://x.com/musepersian)
- وب‌سایت: [dalroot.github.io/muse-cleaner-site](https://dalroot.github.io/muse-cleaner-site/)
- حمایت مالی: [بخش حمایت سایت](https://dalroot.github.io/muse-cleaner-site/#donate)

---

## تقدیم

> **تقدیم به مردم ایران، کوبا، سوریه، کرهٔ شمالی، روسیه، بلاروس، ونزوئلا،
> میانمار — و هر سرزمینی که گیت تحریم میان انسان و ابزارهای دنیای مدرن
> ایستاده است.**
>
> شما هیچ گناهی ندارید. جغرافیا جرم نیست و گیتی که سیاست ساخته نباید
> تصمیم بگیرد چه کسی حق یادگرفتن، ساختن و خلق‌کردن دارد. این ابزار
> مال شماست؛ رایگان و برای همیشه.
>
> 🇮🇷 🇨🇺 🇸🇾 🇰🇵 🇷🇺 🇧🇾 🇻🇪 🇲🇲
>
> *همه حق دارند از این ابزارها استفاده کنند.*

---

Muse Cleaner پروژه‌ای مستقل است؛ ساختهٔ
[dalroot](https://github.com/dalroot) با کمک میوز. هیچ وابستگی رسمی به
Meta ندارد.

</div>
