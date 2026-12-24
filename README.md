# HTMX解剖室(http-anatomy-web)

<!-- tech-stack:start (auto-generated) -->
<p align="center">
  <img src="https://img.shields.io/badge/Go-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/HTMX-3D72D7?style=for-the-badge&logo=htmx&logoColor=white" alt="HTMX">
  <img src="https://img.shields.io/badge/Docker-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker">
  <img src="https://img.shields.io/badge/GHCR-181717?style=for-the-badge&logo=github&logoColor=white" alt="GHCR">
  <img src="https://img.shields.io/badge/NGINX_Proxy-009639?style=for-the-badge&logo=nginx&logoColor=white" alt="NGINX Proxy">
  <img src="https://img.shields.io/badge/GitHub_Actions-2088FF?style=for-the-badge&logo=githubactions&logoColor=white" alt="GitHub Actions">
</p>
<!-- tech-stack:end -->

任意の HTML 要素から GET 以外の HTTP メソッド(POST / PATCH / DELETE)を直接発行できる HTMX の本質を、
視覚的に「解剖(Anatomy)」して学ぶインタラクティブ教材。JavaScript による状態管理を持たず、
サーバが返す **HTML 断片だけ**で画面を駆動する。さらに **Out-of-Band (OOB) swap** により、
単一の HTTP レスポンスで画面内のまったく異なる 2 領域(左の操作対象と右のインスペクター)を同時に書き換える。

**開く**: https://http-anatomy.riumu.net/

## クイックスタート
```sh
go run .            # → http://localhost:8080
```
ブラウザで開いたら、右上の **使い方** を押すと手順が出る。**「通信の中身を見る」（インスペクター）を見ながら**操作するのがコツ。
インスペクターは広い画面では右に並び、狭い画面では最新の 1 往復が下端に出たままになる。

1. タスクを**追加** → `POST /api/todos 201`（+ `HX-Trigger` トースト）
2. **✓ で完了トグル** → `PATCH`（部分更新。送った本文は空で、変わるのは `done` だけ）
3. 名前を**編集して Enter**（か「保存」） → `PUT`（全置換・冪等。変えていない `done` も送る）
4. **削除** → `DELETE`（`hx-confirm` の確認後に行が消える）
5. **同名を再追加** → `409 Conflict`（エラーも可視化）
6. 検索ボックスに**入力** → 300ms 後に絞込（`hx-trigger` + クエリ文字列）/ すべて・未完了・完了でフィルタ
7. 右上の**明るくする／暗くする** → Cookie 保存 + `HX-Redirect` でリロード

## コア体験
- **非 GET の直接発行**: 標準 HTML では出せない POST / PATCH / DELETE を、ボタンやフォームから直接サーバへ叩き込む。
- **OOB で 2 領域同時更新**: 1 レスポンスに「主フラグメント」と「`hx-swap-oob` 付きインスペクター」を同梱し、左右を同時に書き換える。
- **裏側の可視化**: 右ペインに実際に飛んだリクエスト(method / path / HX-* ヘッダ / 送った本文)とレスポンス(status / Content-Type / 返却 HTML 断片)、直近 10 件の交信履歴を表示。
- **PUT と PATCH の違い**: 更新のたびに、項目ごとの前の値と今の値、変わったか・そのままか、本文で送ったかどうかを並べて見せる。
- **訪問者ごとに分離**: Cookie `ha_session` で訪問者ごとに独立した状態(Todos / Users / 履歴)を保持。別のブラウザやシークレットウィンドウで開けば、別セッションとして試せる。
- **JS 状態管理なし**: クライアント側の状態は持たず、サーバが返す HTML がそのまま唯一の真実。

> ⚠️ **状態は揮発する。** Todo / Users はメモリ上にのみ保持され、プロセス再起動ですべて消える(永続化なし)。
> メモリを使い切られないよう、覚えておく訪問者は 500 人まで(しばらく来ていない人から消える)、一覧は 30 件ずつ、呼び出しは接続元ごとに 1 分 1,200 回までにしている。

## スタック
- **言語 / ランタイム**: Go(標準ライブラリ中心 — `net/http`, `html/template`, `go:embed`)
- **フロント**: HTMX(CDN)のみ。外部 JS フレームワーク・独自状態管理なし
- **状態**: セッション別 in-memory ストア(`sync.Mutex` 保護)
- **デプロイ**: Docker(distroless)イメージを GHCR に発行 → 自前 VPS で pull
- **CI**: GitHub Actions(`gofmt --check` / `go vet` / `go test`、および GHCR への build & push)

## 開発セットアップ

### 1. ツールチェーン
Go 1.26 以降(`go.mod` と CI に合わせる)。

### 2. ビルドとテスト
```sh
go build ./...                # ビルド
go test ./...                 # 全テスト(41 件)
go vet ./... && gofmt -l .    # 静的チェック(CI と同じ)
```

### 3. 起動
```sh
go run .               # http://localhost:8080
PORT=9000 go run .     # ポート変更
```
起動時に localhost と **LAN の URL** を表示する。同一ネットワークの別端末からも開け、
**訪問者ごとに独立したセッション**(Cookie `ha_session`)で状態が分離される。

## 主要ルート
| メソッド | パス | 内容 |
|---|---|---|
| `GET` | `/` | 2 ペインのページ全体(初回に Cookie 発行) |
| `GET` | `/fragments/todos` , `/fragments/users` | タブ中身 + インスペクター OOB。`?q=&filter=all\|active\|done` で検索・絞込 |
| `GET` | `/theme/toggle` | テーマ切替(Cookie `ha_theme`)→ `HX-Redirect` でリロード |
| `GET` | `/icon.svg` , `/og.jpg` | アイコンと共有画像(`internal/web/static/`) |
| `POST` | `/api/todos` , `/api/users` | 追加 → 新行 + OOB。重複タイトルは 409 |
| `PUT` | `/api/todos/{id}` | **全置換**(title+done をまとめて・冪等) |
| `PATCH` | `/api/todos/{id}` | **部分更新**(`title` あり=改名 / なし=完了トグル) |
| `PATCH` | `/api/users/{id}` | 改名・メール更新 |
| `DELETE` | `/api/todos/{id}` , `/api/users/{id}` | 削除(行の断片は空)+ OOB |

不正 id / 不在リソースは 404、必須値欠落は 422、重複と一覧の満杯は 409 を **HTML 断片**で返す。
`HX-Retarget: closest .slot` と `HX-Reswap: beforeend` を付け、エラー断片は押した行・フォームの中に出す(行は置き換えない)。
htmx 既定は 4xx を swap しないため、`htmx-config` の `responseHandling` を上書きして
エラー断片とインスペクター OOB がブラウザでも表示されるようにしている。
5xx・429(呼び出しすぎ)・無応答・15 秒の時間切れは swap せず、最新の交信の行に「届きません」と出す。

## 学べる HTTP / HTMX 概念
- **HTTP メソッド**: GET / POST / PUT(全置換・冪等) / PATCH(部分更新) / DELETE
- **ステータス**: 201 / 200 / 404 / 409(重複・満杯) / 422(検証)、エラー応答の swap 設定
- **レスポンスヘッダ**: `HX-Trigger`(トースト発火) / `HX-Redirect`(クライアントリダイレクト)/ `HX-Retarget`・`HX-Reswap`(エラーの置き場所)をインスペクターで可視化
- **HTMX パターン**: OOB swap、swap 戦略(beforeend / outerHTML / innerHTML)、
  `hx-trigger`(`input changed delay:300ms`)、`hx-include`、`hx-select`、`hx-confirm`
- **状態の置き場所**: Cookie + サーバレンダリング(テーマ・セッション)。クライアント側の状態管理は持たない

## OOB の仕組み(教材の核心)
各 CRUD レスポンスは 2 部構成で返る。
1. **主フラグメント** — `hx-target` が指す要素を差し替える HTML(例: 新しい Todo 行)。
   Todo の変更では、一覧の上の件数 `<span id="todo-count" hx-swap-oob="true">` も並べて返す
2. **インスペクター断片** — `<div id="http-inspector" hx-swap-oob="true">…</div>`

サーバは主フラグメントの文字列を**先に生成して捕捉**し、その内容をエスケープしてインスペクター断片に埋め込む
(インスペクター自身の OOB ブロックは表示本文に含めないため再帰しない)。これにより
「1 リクエストで左の行と右のインスペクターが同時に書き換わる」HATEOAS を体感できる。

## プロジェクト構成
- `main.go` … 起動・`PORT` 読取・localhost / LAN URL 表示
- `internal/model/` … `Todo` / `User` / `Exchange`(ドメイン型・依存なし)
- `internal/store/` … セッション別 in-memory ストア(mutex 保護・採番・履歴 trim)
- `internal/inspector/` … リクエスト + 主フラグメント → `Exchange` 整形
- `internal/web/` … ルーティング・Cookie・CRUD ハンドラ・テンプレートと静的ファイル(`go:embed`)
- `.kiro/specs/http-anatomy/` … SDD spec(requirements / design / tasks)

## デプロイ
バックエンド(常駐 Go サーバ + サーバ側状態保持)のため **GitHub Pages では公開できない**。
`main` への push で GitHub Actions が Docker イメージをビルドして GHCR に発行し、サーバでは
`docker-compose.prod.yml` で pull して、リバースプロキシの下で動かす。DB なし・単一コンテナで、状態は in-memory(揮発)。

`docker build` でローカルでもコンテナ起動できる(`PORT` 環境変数を尊重)。

> 公開先の URL は、この README の頭にある。サーバの接続先と、証明書の連絡先などの設定値は、公開リポジトリには含めない
> (設定値は設置先の `.env` に置く。書き方は `.env.example`)。

## 範囲外
永続化(DB)/ 認証 / セッション失効(TTL)/ ユーザー間共有 / リアルタイム配信 / AI。

## ライセンス
個人プロジェクト — 閲覧・実行・学習は自由。
