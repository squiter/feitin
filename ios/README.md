# Feitin iOS App

Native SwiftUI iOS 17+ client for Feitin, built on top of `FeitinCore`.

## Setup

1. Install [XcodeGen](https://github.com/yonaskolb/XcodeGen):
   ```bash
   brew install xcodegen
   ```
2. Generate `Feitin.xcodeproj` from `ios/`:
   ```bash
   cd ios
   xcodegen generate
   open Feitin.xcodeproj
   ```
3. In Xcode, select your Development Team under **Signing & Capabilities**.

## 1Password & iOS AutoFill (Associated Domains)

To let 1Password and iOS Keychain match your self-hosted server URL automatically:

1. Set `FEITIN_ASSOCIATED_DOMAIN` in `ios/project.yml` (or your Xcode build settings) to your server's hostname, e.g. `feitin.example.com`.
2. Ensure `FeitinApp/Feitin.entitlements` includes:
   ```xml
   <key>com.apple.developer.associated-domains</key>
   <array>
     <string>webcredentials:$(FEITIN_ASSOCIATED_DOMAIN)</string>
   </array>
   ```
3. Configure `FEITIN_APPLE_APP_ID` (format: `TEAMID.com.example.feitin`) on your Feitin backend so `/.well-known/apple-app-site-association` serves your app ID.
