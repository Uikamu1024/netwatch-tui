# netwatch-tui

ターミナルで動く、プロセス別のネットワーク帯域モニター。`nettop`をラップして1秒ごとの送受信量をTUIで表示する。

## 使い方

```bash
go build -o netwatch-tui .
./netwatch-tui
```

`q` または `Ctrl+C` で終了。

## 仕組み

`nettop -P -x -d -L 0 -J bytes_in,bytes_out -t external` をサブプロセスとして起動し、
CSV出力をパースして1秒ごとの差分（delta）をテーブル表示している。
root権限は不要。
