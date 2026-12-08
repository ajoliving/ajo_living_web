# 商城專用測試站

商城分支使用 `shop-service`。此倉庫的新分支名稱採用業務語義，省略工具前綴。

- 測試網域為 `https://shop-test.ajoliving.skylinedances.com`。商城入口為 `/shop`，管理入口為 `/shop/manage`。
- 應用伺服器部署目錄為 `/home/admin/ajoliving-shop-test`，Docker Compose 專案為 `ajoliving-shop-test`。網頁和 API 只監聽本機 `20049` 和 `20050`，獨立 PostgreSQL 和 Redis 分別使用本機 `45434` 和 `6384`。
- 專用 Nginx、Go 服務及 FRP 由 `ajoliving_shop_test_nginx`、`ajoliving_shop_test_server`、`ajoliving_shop_test_frp` 管理。網關的獨立 HTTPS 虛擬主機經 `ajoliving-shop-test-web` 轉送，TLS 憑證由 ACME DNS 驗證續期。
- 測試站使用獨立的測試資料、簽名密鑰和本地測試帳戶。僅開放商城及所需工作階段接口。內建管理員初始化、公開註冊、真實 iSmart、付款、短信、郵件及 OSS 寫入均停用。只使用合成商品及收件資料，站點回應附帶 `noindex`。

## 發布

在 `shop-service` 提交待測版本後執行：

```bash
./deploy_shop_test.sh
```

腳本從 Git 提交建立前後端，核對上傳產物，切換本測試站的 `current`，並重新啟動本測試站 API。資料庫和快取由獨立的 Compose 卷保留。若 readiness 或商城商品接口檢查失敗，腳本切回上一版。可用 `SHOP_TEST_SSH_CONFIG` 及 `SHOP_TEST_KNOWN_HOSTS` 指定本機 SSH 設定及可信主機清單。

部署後驗證 `/api/v1/health/ready`、`/api/v1/shop/products`、商城入口及管理員與普通會員兩個角色。用測試帳戶驗證上架、下單及履約。測試帳戶密碼、資料庫密碼、簽名密鑰和網關轉送憑據透過伺服器私有設定管理。

### 本地測試帳戶改密

商城的 Nginx 在 API 白名單內以精確路徑代理 `/api/v1/me/change-password`。應用以 `LOCAL_TEST_LOGIN=true` 選用本地電郵憑證改密，須先通過會員登入及目前密碼檢查。驗收時以獨立測試帳戶核對錯誤密碼提示、改密成功、舊密碼登入失敗及新密碼登入成功。

### SmartClub 購物積分

商城管理的「AJO 積分設定」可調整抵扣及回贈比例，預設為 100 積分抵 HK$1、實付商品金額每 HK$1 回贈 10 積分。積分僅抵扣商品金額；回贈以抵扣後的商品實付金額計算，向下取整並於送達或取貨後發放。訪客可按原有方式購買，會員使用現有 AJO 錢包。取消及付款逾時會退回該訂單扣除的積分，確認全額退款時同時沖回已發放的回贈。若會員已用掉回贈，沖回可使餘額暫時為負，後續積分入賬會自然抵銷該差額。

## SmartClub 展示商品

12 月 5 日從 SmartClub 資產快照選出 20 件有商品說明、價格、可核對分類及完整原圖相冊的商品，匯入專用測試站。涵蓋 24 個規格、22 個來源分類與 64 張原圖。各規格的測試站可售庫存為零。收款驗收使用獨立的合成 HK$1 商品。

展示圖片存放在本測試站的 `shared/smartclub-demo`，由 `/smartclub-demo/` 提供。匯入快照保存於本測試站 `private/smartclub-demo-20261205.json`。其他 SmartClub 資產待正式遷移確認後處理。

## AJO 收款渠道測試聯調

- 在伺服器私有設定的 `SHOP_EASYLINK_CHANNELS` 列出已批准供 SmartClub 使用的渠道。正式環境沿用 `EASYLINK_*` 的好易聯商戶及應用。微信掃碼及支付寶掃碼各自需要專用應用設定。
- 若測試站的錢包使用既有正式商戶，商城聯調可使用獨立的 `AJO_EASYLINK_ENV=sandbox`、`AJO_EASYLINK_MCH_NO`、`AJO_EASYLINK_<CHANNEL>_APP_ID` 及 `APP_SECRET`，按渠道需要另填 `CHANNEL_EXTRA`。訪客在至少一個核准渠道啟用後才可線上下單。
- 付款回調使用 `APP_API_PUBLIC_BASE_URL` 的 `/api/v1/shop/payments/easylink/notify`，付款後返回 `APP_PUBLIC_BASE_URL` 的商城訂單頁。若使用獨立 HTTPS origin，分別以 `SHOP_EASYLINK_NOTIFY_BASE_URL` 及 `SHOP_EASYLINK_RETURN_BASE_URL` 設定。
- 聯調以已確認的測試渠道驗證重複回調、逾時及查詢補償。測試網關可能連到真實付款渠道，模擬驗收及渠道聯調分別記錄。

## 2026-12-01 好易聯生產預檢

- 以 [.env 所對應的官方生產網關](https://ts-api-pay.gnete.com.hk/guide/rule/InterfaceRule.html)核對 POS 參考配置。微信 H5、微信掃碼、支付寶 H5 與支付寶掃碼使用各自的生產應用，雲閃付掃碼使用參考服務的 `UP_OP` 相容映射。Word 交接文件中的兩組商戶應用皆與 POS 生產配置不同，保留於測試憑據範圍。生產憑據由服務端私有設定讀取。
- 五個 `wayCode` 均取得已驗簽的生產待付款回應。兩個 H5 回應為 `payurl`，其餘掃碼回應為 `codeUrl`。12 月 2 日，微信掃碼已實扣 HK$1，核對了 AJO 回調和好易聯查單。其餘四筆未扣款及已關單。
- 實扣聯調用隔離商城資料庫和專用 HTTPS 回調。為每個渠道建立合成 HK$1 訂單，由付款人自行確認付款。核對付款、回調和查單後，在原付款渠道人工退款，確認成功後於 AJO 登記。
- 好易聯拒絕該筆微信測試單的 API 退款。該次未在網關生成退款記錄。12 月 5 日確認使用人工退款，待原付款渠道實際退款成功後，在商城管理頁標記已退款。
- 12 月 5 日，微信 H5 與支付寶 H5 各實扣 HK$1，核實了網關簽名查單，以及 15:03 及 15:12（香港時間）由 AJO 接收的各自付款回調。測試款項按人工退款流程處理。
- 同日，AlipayHK 掃碼在第二筆新單顯示 `ILLEGAL_PARTNER_EXTERFACE`。兩筆掃碼單均未扣款及已關單。按[支付寶官方錯誤說明](https://help.alipay.com/support/help_detail.htm?help_id=397107)，交好易聯核對該生產商戶的 AlipayHK 主掃接口權限與渠道路由後再驗收。雲閃付按確認暫停，測試單未扣款及已關單。測試站已恢復普通配置。

## 順豐自取網點

在商城 API 私有設定中，將 `SHOP_SF_POINTS_FILE` 設為可寫入目錄下的絕對路徑。商城 API 啟動時讀取已保存的名單，並立即及每小時按區從[順豐香港服務網點查詢](https://hk.sf-express.com/hk/tc/store)更新。首次可從尚未存在的檔案開始。結帳依香港島、九龍、新界及地區篩選順豐站和自助櫃，並標示住戶專用和限制進出的網點。合作點、便利店、明確只供員工或學生使用、暫停服務、只可寄件、冷運專用及另收自取附加費的網點不納入普通件自取。

刷新成功後，新名單立即生效。刷新失敗或覆蓋大幅減少時，沿用上次成功名單。使用 `/api/v1/shop/sf-pickup-points`、地圖及 API 日誌核對結果。管理員在「配送及自取設定」設定統一運費、免郵門檻及 AJO 自取地址。出貨時在順豐手動開立運單，並將單號回填商城。
