# Changelog

## v1.1.0

PhotiOS now works with Android phones as well as iPhones, scans much faster, and has a new interface.

### New
- **Android phones and memory cards** are detected alongside iPhones, and several devices can be connected at once.
- **Start picking photos while the scan is still running.** Photos are read newest first and large videos last, with the speed and time left on screen. You can stop at any point and keep what was found.
- **Drag photos** onto Upload or To album, and browse with a new full-screen preview.
- **New interface** with smooth animations, which turn off when Windows is set to reduce motion.

### Faster
- Phones are found directly through Windows. PhotiOS no longer starts PowerShell every few seconds.
- Each photo is read over USB only once. Later scans skip everything already checked.
- Photos that are already backed up are no longer copied to your disk.
- The photo grid stays smooth with tens of thousands of photos.

### Fixed
- Notifications no longer cover the upload buttons.
- Uploading to an album could start twice and lose the album.
- Photos with the same name in different folders were skipped.
- Live Photos from a phone were sent without their video.
- After switching Google accounts, some photos that were not backed up could be missing from the list.
- MKV, WebM, AVI, WMV, MPEG and several camera RAW formats were rejected as damaged.
- Adding to an existing album now uses the album's link. Typing a name used to create a second album.
