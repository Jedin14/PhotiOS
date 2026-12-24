# PhotiOS

Back up your iPhone or Android phone to Google Photos from your PC. Plug in the phone, see what is not backed up yet, and upload it in original quality.

![PhotiOS showing connected phones, a scan, the photo grid and the preview](readme_assets/app_demo.webp)

## Download

**[Download PhotiOS](https://github.com/Jedin14/PhotiOS/releases/latest)**. For Windows, choose `gotohp-x64.exe`, which is named after the engine PhotiOS is built on. There is nothing to install: just run it.

The app is not signed, so Windows may show a warning the first time. Click **More info**, then **Run anyway**.

| | Windows | macOS and Linux |
|---|---|---|
| iPhone and Android detection over USB | Yes | No |
| Memory cards and cameras that show up as a drive | Yes | Yes |
| Uploading files and folders | Yes | Yes |
| Command line | Yes | Yes |

## Get started

1. Open PhotiOS and [connect your Google account](#sign-in).
2. Plug in your phone and unlock it.
   - **iPhone**: tap **Trust**.
   - **Android**: open the USB notification and choose **File transfer**.
3. Click **Scan**. New photos appear while the scan runs, so you can start right away.
4. Pick the photos you want and click **Upload** or **To album**.

The first scan reads every photo once and can take a while. Later scans only read what is new. See the [user guide](USER_GUIDE.md) for tips on making it faster, albums, settings and troubleshooting.

## Features

**Phones**
- Finds iPhones, Android phones and memory cards when they are plugged in, several at a time
- Shows only photos and videos that are not in your Google Photos library yet
- Reads newest photos first and large videos last, with speed and time left
- Never changes anything on the phone: access is read-only

**Uploading**
- Original quality, or Storage Saver if you prefer
- To a new album, an existing one, or one album per folder on the phone
- Apple Live Photos can be uploaded as one item, photo and video together
- Skips files that are already in your account
- Drag and drop files and folders, with optional scanning of subfolders
- Several Google accounts

**Interface**
- Thumbnails and full-screen preview, including HEIC and video
- Drag photos onto a button to upload just those
- Stays smooth with tens of thousands of photos

### Storage quota

By default, PhotiOS identifies itself to Google as an original Pixel XL, whose uploads do not count against your storage. You can turn this off in **Settings** so that uploads use your normal quota.

> [!WARNING]
> PhotiOS is unofficial and not affiliated with Google. It uses Google Photos in ways Google does not support, which may go against its terms of service, and it could stop working at any time. Use it at your own risk, and do not let it be the only copy of your photos.

## CLI usage

Download the `gotohp-cli` release artifact for your platform. It runs without the GUI.

```shell
gotohp-cli upload /path/to/photos --recursive --threads 5
gotohp-cli creds add "<oauth_token cookie value>"   # Embedded Setup sign-in, see below
gotohp-cli creds add "androidId=..."                 # or a raw credential string
gotohp-cli creds add - < token.txt                   # or read either from stdin
gotohp-cli creds set user@gmail.com
```

The CLI shares the config file with the GUI, but reads only the stored credentials from it. Everything else (proxy, quality, upload behaviour) is set by flags, so a scripted run is unaffected by preferences changed in the GUI. Pass `--config <path>` to use a different config file and `--account <email>` to upload with a specific stored account.

Run `gotohp-cli help` or `gotohp-cli upload --help` for all commands and options.

The app itself runs the same CLI when given a command, e.g. `gotohp-x64.exe upload ...`.

## Sign in

### Option 1 - Embedded setup

1. Open PhotiOS and click **Add Google account**.
2. Click **Open Google sign-in** and sign in with the account you want to add.
3. Sign in on the Google Embedded Setup page and click **I agree**. The page may keep loading forever; this is expected.
4. Open the browser developer tools. Under Application or Storage, open Cookies for `accounts.google.com`.
5. Copy only the value of the `oauth_token` cookie and paste it into PhotiOS.
6. Click **Connect account**.

From the CLI, open the same page yourself and run `gotohp-cli creds add "<oauth_token value>"`.

### Option 2 - ReVanced. No root required

<details>
  <summary><strong>Click to expand</strong></summary>

1. Install Google Photos ReVanced on your android device/emulator.
   - Install GmsCore [https://github.com/ReVanced/GmsCore/releases](https://github.com/ReVanced/GmsCore/releases)
   - Install patched apk [https://github.com/RookieEnough/Morphe-AutoBuilds/releases](https://github.com/RookieEnough/Morphe-AutoBuilds/releases) or patch it yourself
2. Connect the device to your PC via ADB.
3. Open the terminal on your PC and execute

   Windows

   ```cmd
   adb logcat | FINDSTR "auth%2Fphotos.native"
   ```

   Linux/Mac

   ```shell
   adb logcat | grep "auth%2Fphotos.native"
   ```

4. If you are already using ReVanced - remove Google Account from GmsCore.
5. Open Google Photos ReVanced on your device and log into your account.
6. One or more identical GmsCore logs should appear in the terminal.
7. Copy text from `androidId=` to the end of the line from any log.
8. That's it! 🎉

</details>

### Option 3 - Official apk. Root required

<details>
  <summary><strong>Click to expand</strong></summary>

1. Get a rooted android device or an emulator.
2. Connect the device to your PC via ADB.
3. Install [HTTP Toolkit](https://httptoolkit.com)
4. In HTTP Toolkit, select Intercept - `Android Device via ADB`. Filter traffic with

   ```text
   contains(https://www.googleapis.com/auth/photos.native)
   ```

   Or if you have an older version of Google Photos, try

   ```text
   contains(www.googleapis.com%2Fauth%2Fplus.photos.readwrite)
   ```

5. Open Google Photos app and login with your account.
6. A single request should appear.  
   Copy request body as text.
7. Add that credential string in PhotiOS.
8. If PhotiOS asks for a token binding key, keep the rooted device connected and click `Read from ADB`. PhotiOS will read the account's `lstBindingKeyAlias` from Android AccountManager and save it into the credential.

#### Troubleshooting

- **No Auth Request Intercepted**
  1. Log out of your Google account.
  2. Log in again.
  3. Try `Android App via Frida` interception method in HTTP Toolkit.
- **Token binding key not found**
  1. Make sure the same Google account is present on the connected device.
  2. Make sure root is available to ADB.

</details>

## Build

You need Go, Node.js and the Wails 3 CLI. Follow the [Wails installation guide](https://v3.wails.io/getting-started/installation/), then run this in the project folder:

```shell
wails3 build
```

The app is written to the `bin` folder. Run the tests with `go test ./core ./internal/cli`.

## Support the project

If PhotiOS is useful to you, you can support its development:

[![Support via PayPal](https://img.shields.io/badge/Donate-PayPal-00457C?style=for-the-badge&logo=paypal&logoColor=white)](https://paypal.me/jedinmathew)

## License and attribution

PhotiOS is licensed under the [MIT License](LICENSE).  
PhotiOS incorporates, builds upon, and extends the open-source [gotohp](https://github.com/xob0t/gotohp) project by [xob0t](https://github.com/xob0t), used under the terms of the MIT License. Special thanks to the gotohp contributors.
