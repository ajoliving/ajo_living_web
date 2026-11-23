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
