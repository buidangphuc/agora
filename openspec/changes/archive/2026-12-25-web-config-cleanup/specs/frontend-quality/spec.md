## ADDED Requirements

### Requirement: Each web setting has one documented way to be set

The README of each web app SHALL list every setting the app reads and say if it is read at build or at run time. A build argument of the app's
Dockerfile SHALL be listed as `build`, and a `NEXT_PUBLIC_` setting without a build argument as `runtime`. Compose SHALL pass a build setting only as a
build argument, because a value in the container environment has no effect on the built image.

#### Scenario: Settings in the README match the Dockerfile
- **WHEN** the unit suite compares the build arguments of each Dockerfile with the settings table of the README
- **THEN** every build argument is listed as `build` and every other `NEXT_PUBLIC_` setting as `runtime`, else the test fails
- **VERIFIED BY**: `packages/web/scripts/app-settings.test.mjs` `lists every build argument as build and every other public setting as runtime`

#### Scenario: Compose passes build settings as build arguments
- **WHEN** the unit suite reads the web services of the compose file
- **THEN** no build setting is in a container environment, and the public URL of the buyer app is a build argument of the buyer and the seller image
- **VERIFIED BY**: `packages/web/scripts/app-settings.test.mjs` `passes build settings as build arguments only`
