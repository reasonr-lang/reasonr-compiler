# Plan: mobile apps

| | |
|---|---|
| **Basis** | Roadmap item 17: a runtime and a catalog for mobile, `--driver mobile`; the criterion of the former stage 8: the same tests on an emulator. The author chose React Native on 2026-12-13 (other technologies may follow) and took the decisions of §9 the same day |
| **Status** | Accepted 2026-12-13, done 2026-12-14 (released with 0.7.7) |
| **Repositories** | `reasonr-mobile` (new: the runtime, the standard catalog, the build tool, the test driver), `reasonr-web` (the shared core), `reasonr-compiler` (the platform's check, the template), `reasonr-dist` (the driver linked), the pilot (`pilot-model`, `pilot-ui`), `reasonr-docs` |

---

## 1. What there is

The language already has the place for mobile:
- `@platforms(web, mobile)` above an app names its platforms (RFC §22.2); the engine checks at build time that every primitive of the app is implemented on each of them;
- a primitive's implementation puts the `rr` label it gets on its elements: `data-rr` on the web, `testID` and the accessibility id on mobile (RFC §22);
- `reasonrd test --driver mobile` is specified (RFC §27): the same acceptance test, its checks through the mobile UI, its setup through the API.

The web side is built: the React runtime (`@tycheg/reasonr-runtime`) runs the screen descriptions the engine serves; the standard catalog on Ant Design (`@tycheg/reasonr-std-ui`); `reasonr-ui` builds a platform's own primitives typed by the interfaces generated from the model; the `web` driver runs tests through Playwright; the manual driver (plan 0036) has a person click a test through.

Nothing runs on a phone. The pilot's Rider and Driver apps are mobile web pages.

## 2. The design

**One core, two shells.** The runtime's logic that knows no DOM — the app API, the session, the screen descriptions and their state, the bindings, the forms, the navigation's state, the texts, the live queries, the receipts — moves from `reasonr-runtime` into a new package `@tycheg/reasonr-core`. The web runtime and the mobile runtime are shells over it: they render, sign in and navigate in their platform's way. A fix to a form's logic lands once.

**The mobile runtime** (`@tycheg/reasonr-mobile`) is a React Native library on Expo:
- the app shell: the stack and tab navigation (React Navigation) from the app's menu, sign-in by OIDC (`expo-auth-session`, the same Keycloak realm as the web) and the test mode;
- the screens are fetched from the engine at start, like the web's: a model change needs no new build of the app, only a catalog change does;
- the platform's services as the runtime's API to the primitives: location, the camera and files, the phone's call, the keyboard.

**The standard catalog** (`@tycheg/reasonr-std-mobile`) implements the standard primitives (`compiler/internal/std/ui.rr`) on React Native's own components and the theme's tokens, typed by the same generated interfaces as the web's. A primitive the mobile catalog lacks fails the platform's check at build time, not at run time.

**The build tool** `reasonr-mobile` does for mobile what `reasonr-ui` does for the web: `dev` (Expo with a platform's own primitives, against a `reasonrd dev`), `types`, `typecheck`, `test` (the primitives' tests with React Native Testing Library), `build` (an Expo dev build for the simulator and the emulator; the stores later), and the list of implemented primitives the engine's check reads.

**A platform's own primitives** live beside the web's: `pilot-ui/mobile/catalogs/<app>/<Primitive>.tsx` with its own `<Primitive>.test.tsx`, typed by the generated interfaces, as the web's rule asks.

**Maps** are MapLibre React Native with the same Theya map style as the web. **Location in the background** (the driver on a shift) is `expo-location` with a background task that calls the model's command, at the interval the model's screen asks for. **Push notifications** wait for the Apple and Firebase accounts: until then the live queries notify while the app is open.

## 3. The `mobile` driver

A Go module in `reasonr-mobile` (`driver/`), a plugin like the web's (`kind.RegisterDriver`), linked by the standard `reasonrd`:
- it speaks WebDriver to **Appium** (XCUITest on iOS, UiAutomator2 on Android), so it serves any mobile technology that labels its elements, not React Native alone;
- `reasonrd mobile install` installs Appium and its two drivers (npm), checks the emulator or the simulator and the app's build;
- a test's actor with a mobile app acts on the device: the driver signs the app in as the actor by a deep link in test mode (`<scheme>://test/as/<actor>`), finds the step's primitive by its `rr` label, acts, and checks the `then` through the UI as the web driver does; an actor whose app is not mobile acts through the API, the setup always does;
- several actors of one test share one device by signing in again (by default) or take one device each (`--devices 2`);
- `--platform android|ios`; screenshots and the device's log of a failed step in the report.

## 4. The pilot

Every roadmap item adds to the pilot. This one gives it:
- **Rider and Driver as mobile apps**: `@platforms(web, mobile)`, their web versions kept;
- **the rider**: ordering with the map, following the car, the tip, the rating;
- **the driver**: going on shift, the job offer with its countdown, the trip step by step with the map, the earnings;
- **the driver's location in the background**, sent to the model during a shift;
- **the drivers' documents photographed** with the camera into the profile (with plan 0042's S3 files);
- **the same acceptance tests on the emulator**: the pilot's tests of Rider and Driver green with `--driver mobile` on Android and iOS.

## 5. The template

`reasonr new` gives the interface part a `mobile/` beside `web/`: the Expo app, a catalog with its own primitive and its test, `make mobile` and `make test-mobile`. The template's app is `@platforms(web, mobile)`.

## 6. CI

- **Android** on every pull request: an emulator on a Linux runner with KVM, the driver's tests and the pilot's mobile tests.
- **iOS** nightly and on a release: a macOS runner, the same tests on a simulator.
- The primitives' tests (`reasonr-mobile test`) on every pull request, without a device.

## 7. Risks

- **The core's extraction breaks the web.** It is the first stage, done alone, with the web's 128 tests and the pilot's web tests as the gate.
- **The emulator is slow and flaky in CI.** A step waits on the label and the engine's confirmation, never on time; the device is booted once per run; a failed step retries the whole test once and reports it.
- **Expo's managed workflow limits the native code.** Dev builds allow native modules; an app that needs more leaves Expo's managed parts (prebuild) without leaving Expo.
- **The local machine has 16 GB.** One emulator or one simulator at a time; the delivery's environments (plan 0042) do not run beside them.

## 8. Other technologies later

The driver speaks Appium and the core knows no React: a native runtime (Swift, Kotlin) or another framework is a new shell and a new catalog over the same screen descriptions and the same labels, and the tests run unchanged.

## 9. Decisions

Taken by the author on 2026-12-13.

| # | Question | Decision |
|---|---|---|
| M1 | React Native's flavor | **Expo**, dev builds, no EAS |
| M2 | Code shared with the web | **The core without the platform in `@tycheg/reasonr-core`**, used by `reasonr-web` and `reasonr-mobile` |
| M3 | The catalog | **The same generated interfaces, a mobile implementation**: `@tycheg/reasonr-std-mobile` and the apps' catalogs in `pilot-ui/mobile`; a missing primitive fails the check |
| M4 | How the model knows the platform | **The app declares its platforms** (`@platforms(web, mobile)`, already in the RFC); the check covers each |
| M5 | The driver | **Appium**, from Go over WebDriver |
| M6 | CI | **Android on every pull request, iOS nightly and on a release** |
| M7 | Maps | **MapLibre React Native with the Theya map style** |
| M8 | Location and pushes | **Location in the background now; no pushes yet**, the live queries while the app is open |
| M9 | Distribution | **Simulators and emulators only**, no stores yet |
| M10 | What the pilot gains | **§4** |

## 10. Stages

| Stage | Result | Done when |
|---|---|---|
| **M0. The core** (done 2026-12-13) | `@tycheg/reasonr-core` out of `reasonr-runtime`; the web runtime over it | The web's tests and the pilot's web tests green on the core; npm `reasonr-core` published with the release |
| **M1. The runtime and the catalog** (done 2026-12-13; the template's `mobile/` with M2) | `reasonr-mobile`: the runtime, the standard catalog with every standard primitive's test, the build tool, the platform's check; the template's `mobile/` | `reasonr new` then `make mobile` shows the template's app on the Android emulator against `reasonrd dev` |
| **M2. The driver on Android** (done 2026-12-14) | The `mobile` driver, `reasonrd mobile install`, the deep link's sign-in, the reports | The template's tests green with `--driver mobile --platform android` |
| **M3. The pilot's Driver** (done 2026-12-14) | The Driver app on mobile: the shift, the offer, the trip, the location in the background, the documents' photos; its catalog in `pilot-ui/mobile` | The pilot's Driver tests green on the emulator |
| **M4. The pilot's Rider** (done 2026-12-14) | The Rider app on mobile with the map | The pilot's Rider tests green on the emulator |
| **M5. iOS and CI** (done 2026-12-14) | The driver on the simulator; the workflows of §6 | The pilot's mobile tests green on iOS; Android in every pull request's CI |
| **M6. Documentation** (done 2026-12-14; checked on the released tools with 0.7.7) | The mobile interface, the catalog, the driver in `reasonr-docs` (both languages) | The documentation's checks pass on the released tools |
