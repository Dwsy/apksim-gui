#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
clang -arch arm64 -dynamiclib -fobjc-arc -O2 -Wall -Wextra -Wno-unused-parameter -framework Cocoa -framework QuartzCore -framework IOSurface -lbsm native/live.m native/surfaceclient.m -o lib/macos-arm64/libapksim-live.dylib -install_name @rpath/libapksim-live.dylib
codesign -s - --force lib/macos-arm64/libapksim-live.dylib
hash=$(shasum -a 256 lib/macos-arm64/libapksim-live.dylib | cut -d' ' -f1)
sed -i '' -E "s/(sha256: \")[[:xdigit:]]{64}(\")/\1$hash\2/" nsgo-natives.yaml
