### Added

- `game/pkg/online/storeverify`: added NSGo-free App Store server verification (`AppStore.VerifyTransaction`, `AppStore.VerifyRenewalInfo`, `AppStore.VerifyNotification`, `AppStore.NotificationHandler`) checking StoreKit 2 JWS `x5c` chains against embedded Apple Root CA - G3, Apple's receipt signing and WWDR intermediate OIDs, ES256 signatures, bundle ID, `AppAppleID` and environment, plus ES256 subscription promotional offer signing (`ParseOfferKey`, `AppStore.SignPromotionalOffer`) (#1642).
