# S2 — USB RX RingBuffer Race Condition Reproducer

## 目的

TinyGo [PR #6583](https://github.com/tinygo-org/tinygo/pull/6583) で報告された、受信 RingBuffer の更新順序に起因するデータ破損が ESP32-S3 でも発生するかを、RP2040 と比較する。シングルコアで IRQ と単一の読み手が競合する条件を調べる。S1（#6303）の受信欠落試験とは目的が異なる。

## 比較構成

| ボード | TinyGo ソース | 受信経路 |
|---|---|---|
| Pico (RP2040) | dev | USB CDC / ring512 |
| M5Stamp S3A (ESP32-S3) | dev | USB Serial/JTAG / Buffered() が FIFO を読み出す |
| M5Stamp S3A (ESP32-S3) | #6583 適用版 | USB Serial/JTAG / IRQ が FIFO を読み出す |

すべて `-scheduler=tasks -serial=usb`。追加 goroutine は使わない。USB OTG は対象外。比較する TinyGo のコミット SHA を各試験とともに記録する。#6583 適用版で旧 RingBuffer が使われていることも確認する。

## 試験手順

1. ホストが短い設定コマンドを送り、デバイスの READY を確認する。
2. ホストは既知の疑似乱数列を連続送信する（既定 20,000 B）。
3. デバイスは最初の1 Bを受信した後、指定時間だけ読み出しを止める（既定20 ms）。読み出し再開直前に `Buffered()` を1回呼んで、その戻り値を記録する。
4. 単一の読み手が `ReadByte()` を高速に繰り返す。読み出しに失敗したときは ESP32-S3 dev でも受信が進むよう `Buffered()` を呼ぶ。
5. 空状態が連続2秒続くか、読み出し開始から10秒経過した時点で終了。デバイスは受信数、位置ごとの内容不一致数、再開時のバッファ占有数を返す。ホストは比較結果を表示する。

`-pause-ms 0` を対照条件、`-pause-ms 20` を満杯を狙う条件とする。20 ms は試験用の初期値であり、満杯を保証しない。必要なら `-pause-ms 100` 等も試す。ESP32-S3 dev では `Buffered()` が FIFO を読み出すため、記録値はその呼び出し後のソフトウェア RingBuffer 占有数である。値が容量未満でも、試験中の一時的な満杯を否定できない。

まず64 B・待機なしで疎通を確認する。その後20,000 Bで各条件を6回以上試す。1試行ごとにボードをリセットする。6回の全通過は競合不存在の証明ではない。

## 実行方法

すべて `tinygo-usb-test` のルートで実行する。TinyGoの各比較版は別途選択しておく。

```sh
mkdir -p build
# Pico
(cd s2/tinygo && tinygo build -target=pico -scheduler=tasks -serial=usb -o ../../build/s2-pico.uf2 .)
# ESP32-S3
(cd s2/tinygo && tinygo build -target=m5stamp-s3a -scheduler=tasks -serial=usb -o ../../build/s2-s3.elf .)
```

書き込みも同様に `cd s2/tinygo` で `tinygo flash -target=<target> -scheduler=tasks -serial=usb .` を実行する。対象ボードのポートを確認する。

```sh
tinygo ports
go -C s2/host run . -port COM12 -size 64 -pause-ms 0
# ボードをリセットしてから次の試行を実行する。
go -C s2/host run . -port COM12 -size 20000 -pause-ms 0
# ボードをリセット。
go -C s2/host run . -port COM12 -size 20000 -pause-ms 20
```

Linux は `-port /dev/ttyACM0` など実際のポートに置き換える。S1 と同じ標準ライブラリベースのホスト用シリアルコードを使用し、追加ライブラリは不要。

## 判定

| Result | 条件 |
|---|---|
| PASS | 受信数一致・内容不一致0 |
| DATA CORRUPTION | 受信数一致・内容不一致あり |
| DATA LOSS | ホストの全量書き込み完了と有効な結果取得後、観測時間内の受信数が少ない |
| COUNT MISMATCH | 受信数が送信数を超えた |
| TIMEOUT | 規定時間内に送受信処理が完了しない |
| ERROR | 通信エラー、無効な応答、引数エラーなど |

DATA LOSS は有限の観測時間における欠落であり、恒久的な欠落と遅延到着を区別しない。受信数不一致時の Mismatch はデータ位置がずれるため破損バイト数とは見なさない。DATA CORRUPTION が生じても、USB を通した試験だけで原因を RingBuffer に断定しない。RP2040 dev の既知の #6303 による欠落は別問題として扱う。

## 検証状況

- ホスト: Linux AMD64 で単体テスト・go vet 成功、Windows AMD64 と Linux ARM64 にクロスビルド成功（Go 1.23.2）。
- TinyGo: ソースの API と対象ボードの build tag を確認。TinyGo 本体のビルド、実機試験、S3 の満杯条件成立は未確認。
