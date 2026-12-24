# PhotiOS (Google Photos for iOS) — Unlimited Storage

An Apple-styled desktop companion for **Google Photos** with **automatic iPhone and Android detection**, **Live Photos pairing**, **album organization**, and **unlimited Original Quality backup (0 bytes Google Drive quota used)**.

> *Open Source notice*: PhotiOS is based on and extends the open-source [gotohp](https://github.com/xob0t/gotohp) engine under the MIT License.

---

## Table of Contents
1. [Quick Start (Running the App)](#1-quick-start)
2. [Phone Auto-Detection & Workflow](#2-phone-auto-detection--workflow)
3. [Photo Grid & Previews](#3-photo-grid--previews)
4. [Upload Options & Album Selection](#4-upload-options--album-selection)
5. [Unlimited Storage & Zero Quota Explained](#5-unlimited-storage--zero-quota-explained)
6. [Apple Live Photos Support](#6-apple-live-photos-support)
7. [Settings Reference](#7-settings-reference)
8. [Connecting Your Google Account](#8-connecting-your-google-account)
9. [Troubleshooting & FAQ](#9-troubleshooting--faq)

---

## 1. Quick Start

Download **`gotohp-x64.exe`** from the [latest release](https://github.com/Jedin14/PhotiOS/releases/latest) and double-click it. The file is named after the engine PhotiOS is built on. There is nothing to install, and you can rename it.

The app is not signed, so Windows may show a *"Windows protected your PC"* box the first time. Click **More info**, then **Run anyway**. If it reports that WebView2 is missing, install Microsoft's free WebView2 Runtime.

---

## 2. Phone Auto-Detection & Workflow

PhotiOS watches for iPhones, Android phones and memory cards through Windows Portable Devices (WPD), the same system File Explorer uses. Access is read-only: nothing on the phone is changed or deleted.

### How it works:
1. **Connect your phone** with a USB cable and **unlock it**.
   * **iPhone**: if prompted with *"Trust This Computer?"*, tap **Trust** and enter your passcode.
   * **Android**: tap the *"Charging this device via USB"* notification and choose **File transfer** (also called *MTP* or *Android Auto*).
2. The phone appears in PhotiOS with its name. Connect several and each gets its own card.
3. Click **Scan**. The button turns into a progress bar while PhotiOS:
   * lists the photos and videos, newest first. On Android it looks in `DCIM` and `Pictures`, including those on an SD card.
   * copies each one, calculates its SHA-1 checksum on the way, and asks Google Photos whether it is already there.
4. Click **Show new** to start picking photos right away. The rest keep arriving while the scan runs, and you can also leave it running in the background.

The first scan has to read every photo once, because Google Photos only recognizes a photo by a fingerprint of its whole content. After that, PhotiOS remembers what it has checked and only reads new photos. Stopping is safe: the next scan continues where this one left off.

#### Making the first scan faster
* **Keep Originals on iPhone**: in the iPhone's **Photos** settings, set **Transfer to Mac or PC** to **Keep Originals**. With *Automatic*, the iPhone converts every photo while sending it, which is slow and lowers quality. Do this before your first upload: if converted copies are already in Google Photos, the originals count as different photos and would be uploaded again.
* **Use a fast cable and port**: the cable is what limits the speed. Phones with USB-C and USB 3 (such as iPhone 15 Pro and most Android flagships) are several times faster with a USB 3 cable in a USB 3 port, often blue or marked *SS*. The charging cable in the box is usually USB 2.
* **Stop early**: photos are read newest first and large videos last. The scan screen shows how far back it has got, so you can stop once the recent ones are done.
* **Keep the phone unlocked** during the first scan.

To look for new photos on a phone that is still connected, click the round arrow on its card. To hide a device, swipe its card to the left or click **X**.

---

## 3. Photo Grid & Previews

* **Real thumbnails for HEIC & MOV**, made by Windows and cached for instant loads.
* **Badges** mark videos, and Live Photos whose video will be uploaded with them. The video part of a Live Photo is only uploaded when **Pair Apple Live Photos** is on.
* **Selection**: click a photo to select or deselect it, or use **All**.
* **Drag to upload**: drag a photo onto **Upload** or **To album**. If it is selected, the whole selection comes along.
* **Preview**: double-click a photo or click the expand icon.
  * **Left / Right Arrow** moves between photos.
  * **Space** toggles selection.
  * **Escape** closes the preview.

---

## 4. Upload Options & Album Selection

When photos are selected, the action bar at the bottom provides two distinct options:

### ☁️ Option A: Upload (Direct Upload)
* Click **Upload** to upload the selected photos directly into your main Google Photos library without creating or adding them to an album.
* 1-click execution — fast and friction-free.

### 📁 Option B: To album (Album Sheet)
Clicking **To album** opens an Apple-styled action sheet with three modes:

1. **✨ New Album**:
   * Type a new album name (e.g. *"Summer Trip"*, *"Family"*).
   * Or click one-tap suggestion chips:
     * `October 2026` (current month)
     * `September 2026`
     * `Phone Photos`
   * Click **Upload** — PhotiOS creates the album in Google Photos and adds all uploaded items to it.
2. **🔗 Existing**:
   * Open the album on [photos.google.com](https://photos.google.com), copy the address from the browser and paste it. The bare `AF1Qip...` key works too.
   * All uploaded photos are added to that album. A name is not enough here, because Google would create a second album with the same name.
3. **🗂️ By folder**:
   * Photos will be automatically grouped into albums named after the phone's folders (e.g. `202609_a` on an iPhone, `Camera` on Android).

---

## 5. Unlimited Storage & Zero Quota Explained

### How 0-Quota Backup Works:
When Google released the original **Google Pixel XL** (2016), Google granted it **lifetime, unlimited original quality backup** that never consumes Google Drive or Google One storage.

* PhotiOS transmits the upload client device profile as `Google Pixel XL` with `Quality: 3` (Original Quality) during the commit phase.
* Google Photos servers process the upload under the Pixel XL promotion:
  * Storage Policy: **Original Quality (Uncompressed)**
  * Quota Charged: **0 Bytes**

### Camera & Lens Metadata are 100% Preserved!
Google Photos separates **Camera Info** from **Upload Client Info**:
* **Camera Details (from photo EXIF)**: Stored and displayed completely intact (e.g., *Apple iPhone 15 Pro, 24mm ƒ/1.78, 48 MP, ISO 64, GPS location*).
* **Backup Details (from upload client)**: Shows *Backed up (Original quality) • Uploaded from Pixel XL*.
* Google Photos displays:
  > **"This item doesn't take up space in your account storage. [Learn more](https://support.google.com/photos?p=how_storage_works)"**

---

## 6. Apple Live Photos Support

When you capture photos on an iPhone, iOS saves both a `.HEIC` image and a companion short `.MOV` video sharing an Apple `Content Identifier`.

* When **Pair Apple Live Photos** is enabled (default), PhotiOS reads the Apple metadata and commits both files together as a single interactive Live Photo.
* In Google Photos (on web and iOS/Android app), you can press and hold to play the photo with motion and sound just like on your iPhone!

---

## 7. Settings Reference

Access settings by clicking the gear icon in the top right:

| Setting | Recommended | Description |
| :--- | :---: | :--- |
| **Upload Threads** | `8` | Number of concurrent network uploads (default 8). |
| **Use Quota** | **OFF** ⚪ | When OFF, uploads spoof Pixel XL for **unlimited 0-quota backup**. Turn ON only if you want uploads to count against your 15 GB quota. |
| **Storage Saver Quality** | **OFF** ⚪ | When OFF, files upload in full **Original Quality**. When ON, files are compressed (spoofing Pixel 2). |
| **Force Upload** | **ON** 🟢 | Re-uploads files even if Google Photos already has a hash match (useful if earlier uploads were made directly from iOS and used quota). |
| **Pair Apple Live Photos** | **ON** 🟢 | Bundles iPhone `.HEIC` + `.MOV` pairs into interactive Live Photos. |
| **Update Existing Photos to Live** | **ON** 🟢 | If a static photo was previously uploaded, this updates it into a Live Photo when its video companion is found. |
| **Disable Unsupported Files Filter** | **OFF** ⚪ | Filters out unsupported files before upload. |
| **Delete From Host After Upload** | **OFF** ⚪ | Keeps local files on your computer. Phones are never changed either way, but when this is ON, photos uploaded from a memory card are deleted from the card. |

---

## 8. Connecting Your Google Account

PhotiOS supports three connection methods:

### Method 1: Embedded Setup (Recommended)
1. In PhotiOS, click **Add Google account** → **Open Google sign-in**.
2. Sign in with your Google account.
3. On the confirmation page, press `F12` to open Developer Tools.
4. Go to **Application** (or **Storage**) → **Cookies** → `accounts.google.com`.
5. Copy the value of the `oauth_token` cookie and paste it into PhotiOS.
6. Click **Connect account**.

### Method 2: Google Photos ReVanced (No root required)
1. Install GmsCore and Google Photos ReVanced on an Android device or emulator.
2. Run `adb logcat | FINDSTR "auth%2Fphotos.native"`.
3. Copy the string starting with `androidId=` into PhotiOS.

---

## 9. Troubleshooting & FAQ

#### Q: My iPhone is plugged in but the app doesn't detect it.
1. **Unlock your iPhone** with Face ID / passcode.
2. If prompted with *"Trust This Computer?"*, tap **Trust**.
3. Ensure the Apple Mobile Device USB Driver is working (iTunes or Apple Devices app from Microsoft Store can help ensure drivers are installed).
4. Re-plug the USB cable.

#### Q: My Android phone is plugged in but the app doesn't detect it.
1. **Unlock the phone** and open the USB notification. Choose **File transfer**. In *charging only* mode, the phone does not show up on the PC at all.
2. Check that the phone appears in File Explorer. If not, try another cable, as some only charge.

#### Q: Some photos could not be read from my iPhone.
With *Optimize iPhone Storage* on, some originals exist only in iCloud. Open them on the phone to download them, or switch to *Download and Keep Originals*, then scan again.

#### Q: How can I verify that an uploaded photo used 0 bytes of storage?
1. Open [photos.google.com](https://photos.google.com).
2. Click any photo and tap the **ⓘ Info** icon.
3. Under the details, check that it says:
   `"This item doesn't take up space in your account storage."`
   and `"Uploaded from Pixel XL"`.
4. Check your Google One storage quota at [one.google.com/storage](https://one.google.com/storage) — the Google Photos usage will not increase.

#### Q: Where are cached files stored?
In `%LOCALAPPDATA%\gotohp\`:
* `phone_cache` holds copies of photos that are not uploaded yet. They are removed at the next scan after uploading.
* `phone_thumbs` holds thumbnails.
* `last_scan.txt` shows how long the last scan took and why, without any file names.
* `phone_index_v1.txt` and `synced_v2.txt` remember what has been checked. Deleting them makes the next scan read the whole phone again.

Older versions copied every photo to `iphone_cache`. It is no longer used and can be deleted to free up space.

---

## 10. Support the Project

If you love having unlimited 0-quota backup for your iPhone photos, please consider supporting the project:

[![Support via PayPal](https://img.shields.io/badge/Donate-PayPal-00457C?style=for-the-badge&logo=paypal&logoColor=white)](https://paypal.me/jedinmathew)

* Direct link: **[paypal.me/jedinmathew](https://paypal.me/jedinmathew)**
