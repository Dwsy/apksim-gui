#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
clang -arch arm64 -mmacosx-version-min=13.0 -dynamiclib -fobjc-arc -O2 -Wall -Wextra -Werror=unguarded-availability-new -Wno-unused-parameter -framework Cocoa -framework QuartzCore -framework IOSurface -lbsm native/live.m native/surfaceclient.m -o lib/macos-arm64/libapksim-live.dylib -install_name @rpath/libapksim-live.dylib
codesign -s - --force lib/macos-arm64/libapksim-live.dylib
hash=$(shasum -a 256 lib/macos-arm64/libapksim-live.dylib | cut -d' ' -f1)
sed -i '' -E "s/(sha256: \")[[:xdigit:]]{64}(\")/\1$hash\2/" nsgo-natives.yaml

test "$(lipo -archs lib/macos-arm64/libapksim-live.dylib)" = arm64
minos=$(otool -l lib/macos-arm64/libapksim-live.dylib | awk '/cmd LC_BUILD_VERSION/{active=1} active && $1=="minos"{print $2; exit}')
test "$minos" = 13.0
{
  printf 'target=darwin/arm64\nminimum_macos=%s\nsdk=%s\n' "$minos" "$(xcrun --sdk macosx --show-sdk-version)"
  clang --version | head -1
} > native/arm64-build-info.txt
shasum -a 256 native/build.sh native/live.m native/surfaceclient.h native/surfaceclient.m lib/macos-arm64/libapksim-live.dylib nsgo-natives.yaml native/arm64-build-info.txt > native/arm64.sha256
