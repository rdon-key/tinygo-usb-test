# RP2040 USB一括実機試験（進行中）

実行開始：2026-12-27 06:25:32 JST。Pico（RP2040）のUSB物理ポートはRaspberry Pi 3の`1-1.2`。試験開始時は`2e8a:0003`、`RPI-RP2`のBOOTSELで、`/dev/sda1`が`/media/user/RPI-RP2`へマウントされていた。ホストはLinux aarch64、Go 1.27.4。実行スクリプトは`run-rp2040.sh --count 1`、最適化はビルド時の既定値。

## ソースと成果物

TinyGo：`fix/rp2040-usb-bus-reset`、HEAD `019d456185ba701871ec2015ed868f3559ebfe3d`。`src/machine/usb.go`、RP2040/RP2350/RP2/RA4M1のUSB関連ファイルに未コミット差分があり、`lib/esp32-svd`にも差分がある。詳細は保存した`tinygo.diff`と`tinygo-status.txt`。コンパイラは`tinygo version 0.46.0-dev-019d4561 windows/amd64`（Go 1.27.1、LLVM 22.1.4）、SHA-256 `c66cd7ea8af6cbc6f3c1728f5bad66c2f8249c6e76a79e5d706bcf272af985af`。TinyGo差分のSHA-256は`effb5f342ccc3e06cbaee4157927c21b173ea123296f3ae01c891714335ded4d`。

試験リポジトリ：`main`、HEAD `b1f8b7ab06d3dacc751bcc65123021ace9f5ac39`。T0～T16/S1/S2の対応、T16試験、手順書、一括スクリプトに追跡・未追跡の作業差分がある。`test-repo-status.txt`と`test-repo-tracked.diff`を保存。試験コードは今回変更していない。

36構成のUF2は`all91-20261226-192930/results.json`に記録されたSHA-256と照合済み。T16は実機BuildIDを含む専用firmwareとmanifestをtasks/cores別に用意した。tasks firmware SHA-256：`cb1c9ffe1d5d62d009810eabd05981fa289eea935918987a7e584d35498a91a1`、cores：`3607b3ff9ff534ae234136661787cbcbe0635d5c8dc3cf6d6f27f0daf6609cc2`。Piの既存ホスト17件は保存済みmanifestのSHA-256と一致し、T16ホストはPiのGo 1.27.4で現行ソースから再ビルドした。転送したbundleのSHA-256は`9c60d668fb58ce712cc4021fb38225a06d975108ae243353130b6f57202ea923`で両端一致。dry-runは36構成を重複なく、T0 tasks→cores、以後試験番号順、S1/S2まで表示した。T15のRP2構成は含まない。

## 進捗と個別結果

試験はT0/tasksのホスト転送後、LED目視判定待ち。`SENT=1`、書き込みFAIL/TIMEOUTは0、ホストの実行時間は4.108秒。ホストだけではLED点灯順を確認できないため、PASSは未判定。T11の独立VBUSハブ・測定receiptは確認できておらず、到達時はSKIP予定。未到達の構成はSKIPではなく未実行と数える。

| 試験 | tasks | cores |
| --- | --- | --- |
| T0 | LED目視判定待ち（USB送信完了） | 未実行 |
| T1 | 未実行 | 未実行 |
| T2 | 未実行 | 未実行 |
| T3 | 未実行 | 未実行 |
| T4 | 未実行 | 未実行 |
| T5 | 未実行 | 未実行 |
| T6 | 未実行 | 未実行 |
| T7 | 未実行 | 未実行 |
| T8 | 未実行 | 未実行 |
| T9 | 未実行 | 未実行 |
| T10 | 未実行 | 未実行 |
| T11 | 未実行（設備不足ならSKIP） | 未実行（設備不足ならSKIP） |
| T12 | 未実行 | 未実行 |
| T13 | 未実行 | 未実行 |
| T14 | 未実行 | 未実行 |
| T16 | 未実行 | 未実行 |
| S1 | 未実行 | 未実行 |
| S2 | 未実行 | 未実行 |

構成集計：PASS 0、FAIL 0、ERROR 0、TIMEOUT 0、NOT_TESTED 0、SKIP 0、判定待ち 1、未実行 35。実行スクリプトはT5の2モード、T14の4モード、T16 coresの通常/競合、S1の2サイズ、S2の3条件を別単位として記録する。今回の記録済み単位はまだ0。

## 操作・時間・異常

確認済みBOOTSELであったため、最初の書き込み前に画面の`READY`確認を1回入力した。T0のLED目視結果は未入力。実際のLED状態に関する異常の有無は未確認。最初の書き込み時間はスクリプトが独立計時していないため**未測定**（ログは保存）。T0ホストの試験時間は4.108秒。全体の所要時間は実行中のため未確定。

残りの構成はLED判定と各構成のBOOTSEL操作を要する。正式反復試験への移行可否は未判定。各構成5回の所要時間は現時点では共通手順書の計画値40～90分を暫定とし、実行済み構成の実測が揃ってから再見積もりする。

保存元：`build/rp2040-batch-20261227/partial-results/`、Piの`/home/user/cdctest/build/rp2040-batch-20261227-0622/results/rp2040-20261227T062532-EyRS0e/`。T0の`console.log`、`t0.csv`、書き込み・列挙ログ、`units.csv`、構成とSHA一覧、dry-runを保存した。既存の実機試験記録は上書きしていない。
