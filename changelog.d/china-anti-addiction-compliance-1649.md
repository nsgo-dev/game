### Added

- `online/antiaddiction`: add strict versioned YAML holiday/workday calendar (`ParseCalendar`, `LoadCalendarFromRoot`, `(*Calendar).Allowed`, `GraceRemaining`), 18-digit PRC Resident ID validation (`ParseResidentID`, ISO 7064 Mod 11-2) and age helpers (`AgeAt`, `AgeFromYearMonth`), `GuestPolicy` trial rules, integer minor-unit fen spending caps (`SpendLimitFen`, `SpendAllowedFen`, `MonthKey`), and concurrent-safe `SpendTracker` using fixed UTC+8 Beijing time without `time/tzdata` (#1649).
- `online/antiaddiction/nppa`: add pure-Go stdlib NPPA anti-addiction real-name verification (`/authentication/check`, `/authentication/query`) and batched login/logout play-behavior reporting (`/behavior/collection/loginout`, `BatchReporter`) with AES-128-GCM encryption and SHA-256 signing (#1649).
- `online/accounts`: add real-name verification (`VerifyRealName`, `QueryRealName`, `POST /v1/me/realname`), play-window and guest-trial enforcement on `Refresh` (`Options.AntiAddiction`, `PlayStatus`, `GET /v1/me/compliance`), atomic monthly minor spending caps in fen (`CheckSpend`, `CheckAndRecordSpend`, `POST /v1/me/spend/check`), login/logout `BehaviorReporter` hooks, and `sqlstore` schema version 5 (`MemoryStore`, `sqlitestore`, `pgstore`) persisting only verification status, birth year/month, and pseudonymized `PI` (#1649).
- `online/liveops`: add `PurchasesOptions.PreCheck` and `PurchasesOptions.PreCheckAsync` hooks consulted before `Buy` and `BuyOffer` open the platform store sheet (#1649).
- `gameui`: add `HealthAdvisoryScreen` (`ChinaHealthAdvisoryTitle`, `ChinaHealthAdvisoryText`, `CADPAAgeRating` 8+/12+/16+/18+, custom `AgeBadgeSlot`, and `HealthAdvisoryDisclosure`) for mainland China start screens (#1649).

### Changed

- `online/accounts/sqlstore`: advance `SchemaVersion` from 4 to 5 to add real-name verification metadata columns on `accounts` and the `account_monthly_spend` table, upgrading version 1, 2, 3, and 4 databases in place (#1649).
