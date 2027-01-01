# T22 実行手順

目的：割り込み遅延下でのCDC双方向エコーの完全性と停止の有無を検証する。[README.md](README.md)と[共通手順](../TEST-PROCEDURE.md)を参照する。

## 1. ビルドと書き込み

READMEのコマンドで対象ボード用のfirmwareとホストをビルドし、TinyGoの版とUF2のSHA-256を記録する。書き込み後、**LEDの点滅を確認**する。

nRF52840のnice!nano互換ボードは、bootloader volumeの`INFO_UF2.TXT`でSoftDeviceがS140 6.xであることを確認してから書き込む。

## 2. 実行

遅延0 µsと100 µsを、それぞれ3回以上実行する。異常試行の自動再実行はしない。

```sh
./build/t22-pc -port "$PORT" -delay-us 0 -duration 60s
./build/t22-pc -port "$PORT" -delay-us 100 -duration 60s
```

遅延はホストから指定するので、条件ごとの再ビルドは不要。ホストは開始前にポートが2.5秒静かになるまで待つ。STALLの後だけ、次の試行の前にボードを再起動する。

## 3. 判定と保存

正常出力例：`Result     : PASS`。判定の意味はREADMEの表に従う。STALLでは**LEDが点滅中か停止か**を必ず記録する。consoleログを`t22/results/<run-id>/`へ保存し、ボード、TinyGo版、遅延、LEDの状態、結果を一覧CSVに記録する。
