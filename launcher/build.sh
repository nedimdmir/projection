#!/usr/bin/env bash
# "Ev" ana ekranını Gradle olmadan derler: aapt2 -> javac -> d8 -> zipalign -> apksigner
set -euo pipefail
cd "$(dirname "$0")"

SDK="${ANDROID_HOME:-$LOCALAPPDATA/Android/Sdk}"
BT="$SDK/build-tools/37.0.0"
JAR="$SDK/platforms/android-37.0/android.jar"
JDK="${JAVA_HOME:?JAVA_HOME ayarlı değil}"
export PATH="$JDK/bin:$PATH"

rm -rf build && mkdir -p build/res build/gen build/classes build/dex

"$BT/aapt2.exe" compile --dir res -o build/res/res.zip
"$BT/aapt2.exe" link -I "$JAR" --manifest AndroidManifest.xml \
  -o build/base.apk --java build/gen build/res/res.zip \
  --min-sdk-version 21 --target-sdk-version 31

javac -encoding UTF-8 --release 8 -nowarn -classpath "$JAR" -d build/classes \
  $(find src build/gen -name '*.java') 2>&1 | grep -v "^warning\|^Note\|bootstrap" || true

"$BT/d8.bat" --release --min-api 21 --lib "$JAR" --output build/dex $(find build/classes -name '*.class')

cp build/base.apk build/unsigned.apk
(cd build/dex && "$JDK/bin/jar" uf ../unsigned.apk classes.dex)
"$BT/zipalign.exe" -f -p 4 build/unsigned.apk build/aligned.apk

# Signing key: kept locally, never committed (see .gitignore).
KS="${EV_KEYSTORE:-$PWD/ev-imza.jks}"
PASS_FILE="$PWD/.ev-keystore-pass"
if [ -z "${EV_KS_PASS:-}" ]; then
  [ -f "$PASS_FILE" ] || head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' > "$PASS_FILE"
  EV_KS_PASS="$(cat "$PASS_FILE")"
fi
if [ ! -f "$KS" ]; then
  keytool -genkeypair -keystore "$KS" -alias ev -keyalg RSA -keysize 2048 -validity 10000 \
    -storepass "$EV_KS_PASS" -keypass "$EV_KS_PASS" -dname "CN=Ev Launcher" >/dev/null
fi
"$BT/apksigner.bat" sign --ks "$KS" --ks-pass "pass:$EV_KS_PASS" --key-pass "pass:$EV_KS_PASS" \
  --out Ev.apk build/aligned.apk
echo "Hazır: $PWD/Ev.apk"
