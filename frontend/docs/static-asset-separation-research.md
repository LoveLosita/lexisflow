# Vite + React SPA 静态资源分离部署调研

> 调研对象：lexisflow 前端（Vite 8 + React 19 + TypeScript）静态资源分离部署方案
> 目标：JS/CSS/图片/字体走国内 CDN，index.html 与后端 API 留在香港服务器，最大化中国大陆用户访问速度
> 文档类型：方案调研，未实际部署

---

## 0. 现状摸底

| 项 | 现状 |
|----|------|
| 前端目录 | `frontend/`，Vite 8.1 + React 19.2 + TS 6.0 |
| `vite.config.ts` | 默认模板，仅 `plugins: [react()]`，无 `base` 配置 |
| `package.json` scripts | `dev` / `build` / `lint` / `preview`，无部署相关脚本 |
| 后端监听 | `127.0.0.1:8081`（docker-compose 中 app 端口映射） |
| 服务器 | 4核8G 香港云主机，nginx 反代，目标受众为中国大陆用户 |
| 仓库性质 | 开源仓库，文档中避免出现真实服务器地址与内部拓扑 |

---

## 1. 整体架构

```
                       ┌─────────────────────┐
                       │   中国大陆用户浏览器  │
                       └──────────┬──────────┘
                                  │
            ┌─────────────────────┼─────────────────────┐
            │                     │                     │
      ① GET /               ② GET /assets/*.js    ③ GET /api/*
      (index.html)          *.css / 图片 / 字体      (动态接口)
            │                     │                     │
            ▼                     ▼                     ▼
   ┌─────────────────┐   ┌─────────────────┐   ┌─────────────────┐
   │   香港服务器     │   │   国内 CDN       │   │   香港服务器     │
   │   nginx :443    │   │ cdn.example.com  │   │   nginx :443    │
   │                 │   │                 │   │                 │
   │  index.html     │   │  OSS/COS/Kodo   │   │  /api/ 反代     │
   │  (no-cache)     │   │  对象存储源站    │   │  → 127.0.0.1:8081│
   │                 │   │  (1 年长缓存)    │   │                 │
   │  /api/ 反代 →   │   └─────────────────┘   │  ↓              │
   │  127.0.0.1:8081 │                         │  Go + Gin       │
   │                 │                         │  ↓              │
   │                 │                         │  MySQL / Redis  │
   └─────────────────┘                         └─────────────────┘
            │
            │ ④ try_files 兜底
            ▼
   SPA fallback → /index.html
```

### Mermaid 版本

```mermaid
flowchart LR
    User[中国大陆用户<br/>浏览器]
    User -->|① GET /<br/>index.html| HK[香港服务器<br/>nginx :443]
    User -->|② GET /assets/*.js<br/>CSS/图片/字体| CDN[国内 CDN<br/>cdn.example.com]
    User -->|③ GET /api/*<br/>动态接口| HK
    CDN -.源站同步.-> OSS[(对象存储<br/>OSS/COS/Kodo)]
    HK -->|反代| Backend[Go + Gin<br/>127.0.0.1:8081]
    Backend --> MySQL[(MySQL)]
    Backend --> Redis[(Redis)]
```

### 关键设计点

1. **index.html 不入 CDN**：体积小（<2KB）、不可长缓存（每次发布会变）、是 SPA 唯一入口，部署在香港服务器最稳。
2. **assets 全部入 CDN**：JS/CSS 文件名带 hash，可长缓存；图片/字体中长缓存。
3. **API 不走 CDN**：动态接口直接到香港服务器，避免 CDN 回源反而增加延迟。
4. **半分离**：HTML 与 assets 物理上分离部署，HTML 在香港 nginx 本地、assets 在国内 CDN。

---

## 2. Vite 构建产物分离方案

### 2.1 vite.config.ts 配置

核心是 `base` 选项。`base` 决定构建产物中所有资源引用 URL 的前缀。

```ts
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 通过环境变量切换 CDN 域名，开发时不设置即默认 '/'
// 开发用 .env.development，生产用 .env.production
const cdnBase = process.env.VITE_CDN_BASE || '/'

export default defineConfig({
  plugins: [react()],
  base: cdnBase, // 例：'https://cdn.example.com/'
  build: {
    assetsDir: 'assets', // 默认值，保持不变
    // Vite 8 默认对 js/css 用 [name]-[hash].js 格式，已支持长缓存
    // public 目录下的资源会被复制到 dist 根，但引用路径会自动加 base 前缀
  },
})
```

#### 配套环境变量文件

`frontend/.env.production`：
```
VITE_CDN_BASE=https://cdn.example.com/
```

`frontend/.env.development`（可不写，默认 '/' 即可）

#### `base` 配置的效果

构建后 `dist/index.html` 的资源引用会从：

```html
<script type="module" src="/assets/index-AbCdEf.js"></script>
<link rel="icon" href="/favicon.svg" />
```

变为：

```html
<script type="module" src="https://cdn.example.com/assets/index-AbCdEf.js"></script>
<link rel="icon" href="https://cdn.example.com/favicon.svg" />
```

注意末尾斜杠：`base` 必须以 `/` 结尾（Vite 官方文档要求），否则资源路径拼接会错。

### 2.2 index.html 部署位置决策

**结论：index.html 部署到香港服务器，不入 CDN。**

| 维度 | 入 CDN | 留香港服务器（推荐） |
|------|--------|---------------------|
| 首屏延迟 | CDN 边缘节点稍快 | 香港服务器 RTT 30-80ms，可接受 |
| 缓存管理 | HTML 不能长缓存，CDN 缓存反而成刷新负担 | nginx 直接 `no-cache`，发布即生效 |
| 发布流程 | 需等 CDN 节点回源刷新 | SSH 替换一个文件即可 |
| 故障隔离 | CDN 挂了连入口都进不去 | CDN 挂了只影响静态资源，HTML 仍可访问（可降级） |
| 安全 | CDN 暴露完整 HTML 结构 | HTML 在自己服务器，可控 |

### 2.3 半分离方案落地步骤

#### 构建产物清单

`npm run build` 后 `dist/` 目录典型结构：

```
dist/
├── index.html              # → 香港服务器
├── favicon.svg             # → CDN（public/ 复制出来的）
├── icons.svg               # → CDN（public/ 复制出来的）
└── assets/
    ├── index-AbCdEf.js     # → CDN
    ├── index-DeFgHi.css    # → CDN
    └── hero-QrStUv.png     # → CDN（src/assets/ import 的）
```

#### 部署分流

| 文件 | 目标 | 上传方式 |
|------|------|----------|
| `dist/index.html` | 香港服务器 `/var/www/lexisflow/index.html` | `scp` / `rsync` |
| `dist/assets/**` | CDN 源站（OSS/COS/Kodo bucket） | `ossutil` / `coscli` / `qshell` |
| `dist/favicon.svg` 等根级静态资源 | CDN 源站 | 同上 |

> **注意**：`public/` 下的资源（favicon、icons 等）会被 Vite 原样复制到 `dist/` 根目录，引用路径被 `base` 前缀化后，必须一并上传到 CDN，否则浏览器从 CDN 拉不到 favicon。

#### 半分离的额外收益

- **HTML 可独立更新**：紧急修复 index.html 中的 meta 标签、title、注入脚本等，无需重传 CDN。
- **回滚成本低**：回滚只需替换 HTML，不需要清理 CDN 旧版本资源（旧 hash 文件保留在 CDN 不影响）。
- **预发布验证**：可在测试环境用同一个 CDN bucket（不同前缀路径）做预发布。

---

## 3. 国内云存储/CDN 选型对比

### 3.1 对比矩阵

| 维度 | 阿里云 OSS + CDN | 腾讯云 COS + CDN | 七牛云 Kodo + CDN |
|------|------------------|------------------|--------------------|
| **存储价格**（标准存储，元/GB/月） | 0.12 | 0.099 | 0.098 |
| **CDN 流量价格**（元/GB，大陆地区） | 0.24 起 | 0.21 起 | 0.24 起 |
| **免费额度** | 无 | COS：新用户首年 50GB 存储 + 10GB 流量 | 个人注册：10GB 存储 + 10GB/月 CDN 流量（长期） |
| **上传工具** | `ossutil`（Go 单二进制） | `coscli`（Go，官方推荐）/ `COSCMD`（Python） | `qshell`（Go 单二进制） |
| **SDK** | 完善，多语言 | 完善，多语言 | 完善，多语言 |
| **CDN 加速效果** | 国内第一梯队 | 国内第一梯队 | CDN 是七牛核心业务，效果优秀 |
| **CDN 域名备案** | 必须 ICP 备案 | 必须 ICP 备案 | 必须 ICP 备案 |
| **控制台易用性** | 功能多但复杂 | 较清爽 | 较清爽 |
| **生态绑定** | 阿里云全家桶 | 腾讯云全家桶 | 独立厂商，迁移成本低 |

> 价格为公开标价，仅供参考，实际以控制台为准；个人开发者可与商务谈折扣或参加活动。

### 3.2 备案问题（关键，必须先解决）

#### 核心事实

**所有国内 CDN 服务商都要求加速域名必须 ICP 备案。** 这是工信部《非经营性互联网信息服务备案管理办法》的硬性规定，不是云厂商的限制——厂商无权绕过。

#### 香港服务器主体能否绕过备案？

**不能。** 备案是域名维度的，跟服务器物理位置无关：

1. **备案主体**可以是个人（中国大陆身份证）或企业（大陆营业执照）。
2. **香港公司、香港身份证、境外主体**均不能直接做 ICP 备案。
3. 备案时填写的"接入服务商"必须是大陆云厂商（阿里云/腾讯云/七牛等都行），与服务器物理位置无关——你买了阿里云的 CDN 服务，阿里云就是接入商。

#### 备案的可行路径

| 方案 | 可行性 | 备注 |
|------|--------|------|
| 用大陆身份证个人备案 | 推荐 | 备案主体是个人，需提供身份证 + 大陆手机号 + 大陆地址（住宅即可） |
| 用大陆企业主体备案 | 推荐 | 如有公司主体，企业备案更稳定，可做经营性备案 |
| 用大陆亲友主体备案 | 不推荐 | 合规风险高，发生纠纷主体本人担责 |
| 用香港主体备案 | 不可行 | 工信部不接受境外主体备案 |
| 不备案，用境外 CDN | 可行但效果打折 | 见下一节 |

#### 备案流程时长

- 个人备案：5-20 个工作日（管局审核时间因省而异）
- 期间网站不能开（CDN 域名也得先备案才能解析到大陆节点）
- 备案号需挂载在网站底部

### 3.3 不备案的替代方案

如果实在无法备案，可考虑以下方案，但加速效果均不如大陆 CDN：

| 方案 | 加速效果 | 成本 | 备注 |
|------|----------|------|------|
| **Cloudflare CDN（Free/Pro）** | 一般 | 免费 / $20/月 | 大陆访问 Cloudflare 节点不稳定，电信/联通体验差异大；Pro 版有 Argo Smart Routing 但仍不如国内 CDN |
| **香港本地 CDN** | 较弱 | 中等 | 本质还是回源香港，加速效果有限 |
| **直连香港服务器（CN2 GIA 优化线路）** | 中等 | 服务器端线路加价 | 不走 CDN，但线路优化的香港服务器大陆访问也能压到 30-50ms；适合静态资源体量小的博客 |
| **Cloudflare + 大陆 ICP 备案（同一域名）** | 较好 | 备案成本 + CF 费用 | 备案后 Cloudflare 在大陆有 Anycast 节点，但稳定性仍不如国内 CDN |

### 3.4 选型建议

#### 推荐路径（按优先级排序）

1. **方案 A：腾讯云 COS + CDN**（如果有大陆主体可备案）
   - 理由：免费额度最大方（首年 50GB 存储 + 10GB 流量），博客这种小体量站点首年可能零成本；`coscli` 是 Go 单二进制，与项目工具链风格契合；CDN 加速效果与阿里云同档。

2. **方案 B：七牛云 Kodo + CDN**（如果有大陆主体可备案，且想要长期免费额度）
   - 理由：注册即送 10GB 存储 + 10GB/月 CDN 流量（长期非首年），对个人博客极友好；CDN 是七牛主业；缺点是免费额度用完后单价略高于腾讯云。

3. **方案 C：阿里云 OSS + CDN**（如果已有阿里云生态）
   - 理由：与阿里云全家桶集成最顺；但无免费额度，单价略高。

4. **方案 D：Cloudflare + 直连香港（如果无法备案）**
   - 理由：Cloudflare 免费版即可用，无需备案；但大陆访问效果不稳定，需配合 CN2 GIA 线路香港服务器才能保证下限。
   - 部署模式调整：`vite.config.ts` 的 `base` 仍可设为 CDN 域名（Cloudflare 边缘缓存），HTML 与 API 都在香港。

#### 决策点

**先确定是否能完成 ICP 备案，再选 CDN 服务商。** 备案是前置条件，不解决就只能在"不备案方案"里挑，选型空间会大幅缩小。

---

## 4. 构建-上传自动化

### 4.1 工具选型

| CDN 服务商 | 推荐工具 | 安装方式 |
|------------|----------|----------|
| 阿里云 OSS | `ossutil` | `brew install aliyun-cli` 或下载二进制 |
| 腾讯云 COS | `coscli` | 下载二进制（Go 单文件） |
| 七牛云 Kodo | `qshell` | 下载二进制 |

> 三者都是单二进制工具，安装后用 `config` 子命令配置 AK/SK 即可。

### 4.2 上传命令示例（以腾讯云 coscli 为例）

```bash
# 上传 assets/ 与根级静态资源到 COS bucket
# --recursive 递归上传，--force 强制覆盖（按 hash 判断是否真的传）
coscli cp dist/assets/ cos://lexisflow-cdn/assets/ --recursive --force
coscli cp dist/favicon.svg cos://lexisflow-cdn/favicon.svg --force
coscli cp dist/icons.svg cos://lexisflow-cdn/icons.svg --force

# 上传 index.html 到香港服务器
scp dist/index.html user@hk-server:/var/www/lexisflow/index.html
```

### 4.3 npm script 方案

`frontend/package.json`（在现有 scripts 基础上追加）：

```json
{
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "lint": "oxlint",
    "preview": "vite preview",
    "deploy:cdn": "node scripts/upload-to-cdn.mjs",
    "deploy:html": "scp dist/index.html ${HK_SERVER}:/var/www/lexisflow/index.html",
    "deploy": "npm run build && npm run deploy:cdn && npm run deploy:html"
  }
}
```

`scripts/upload-to-cdn.mjs` 用对应厂商 SDK 写上传逻辑（约 50 行，按文件类型设置 Cache-Control）。

### 4.4 Makefile 方案（推荐，与项目现有风格一致）

项目根目录已有 `Makefile` 聚合前后端命令，建议在原 Makefile 中追加目标：

```makefile
# 在现有 Makefile 末尾追加

CDN_BUCKET ?= lexisflow-cdn
HK_SERVER  ?= user@hk-server
DEPLOY_DIR ?= /var/www/lexisflow

.PHONY: frontend-build frontend-deploy-cdn frontend-deploy-html frontend-deploy

frontend-build:
	cd frontend && npm run build

# 上传 assets 与根级静态资源到 CDN
frontend-deploy-cdn: frontend-build
	coscli cp frontend/dist/assets/ cos://$(CDN_BUCKET)/assets/ --recursive --force
	coscli cp frontend/dist/favicon.svg cos://$(CDN_BUCKET)/favicon.svg --force
	coscli cp frontend/dist/icons.svg cos://$(CDN_BUCKET)/icons.svg --force

# 上传 index.html 到香港服务器
frontend-deploy-html: frontend-build
	scp frontend/dist/index.html $(HK_SERVER):$(DEPLOY_DIR)/index.html

# 一键发布：构建 + 上传 CDN + 上传 HTML
frontend-deploy: frontend-deploy-cdn frontend-deploy-html
	@echo "前端部署完成：CDN 已更新，index.html 已推送到 $(HK_SERVER)"
```

使用：
```bash
make frontend-deploy         # 一键发布
make frontend-deploy-cdn     # 只更新 CDN 资源
make frontend-deploy-html    # 只更新 index.html
```

### 4.5 缓存策略

| 资源类型 | Cache-Control | 实现位置 |
|----------|---------------|----------|
| `index.html` | `no-cache, must-revalidate` | 香港服务器 nginx `add_header` |
| `assets/*.js` / `*.css`（带 hash） | `public, max-age=31536000, immutable` | CDN 源站对象元数据 |
| 图片（`*.png` / `*.jpg` / `*.webp`） | `public, max-age=2592000`（30 天） | CDN 源站对象元数据 |
| 字体（`*.woff2` / `*.woff`） | `public, max-age=31536000, immutable`（1 年） | CDN 源站对象元数据 |
| `favicon.svg` / `icons.svg` | `public, max-age=2592000`（30 天） | CDN 源站对象元数据 |

#### 关键点

- **JS/CSS 文件名带 hash**：Vite 默认 `[name]-[hash].js`，内容变 hash 就变，所以 `immutable` 是安全的——浏览器永不回源，发布新版自动换 URL。
- **图片/字体不带 hash**（Vite 默认对 `<img src>` import 的图片会加 hash，但 `public/` 下的不会），所以图片用中等缓存而不是长缓存，避免发布后用户看到旧图。
- **HTML 永不缓存**：每次请求都拉最新 HTML，HTML 里写的是最新 hash 的 JS/CSS URL，从而带动资源更新。

#### coscli 上传时设置 Cache-Control

```bash
# 给 js/css 设置 1 年 immutable
coscli cp dist/assets/ cos://bucket/assets/ --recursive --force \
  --metadata "Cache-Control:public, max-age=31536000, immutable" \
  --include "*.js,*.css"

# 给图片设置 30 天
coscli cp dist/assets/ cos://bucket/assets/ --recursive --force \
  --metadata "Cache-Control:public, max-age=2592000" \
  --include "*.png,*.jpg,*.webp,*.svg"
```

> 也可以在 COS 控制台为整个 bucket 配置生命周期规则与默认元数据，命令行上传时省去 `--metadata` 参数。

---

## 5. 路由与 SPA fallback

### 5.1 nginx 配置示例

香港服务器 nginx 配置（HTTPS，静态资源走 CDN，API 走后端，其他 fallback 到 index.html）：

```nginx
# /etc/nginx/sites-available/lexisflow.conf
server {
    listen 443 ssl http2;
    server_name lexisflow.example.com;  # 替换为真实域名

    ssl_certificate     /etc/nginx/ssl/lexisflow.crt;
    ssl_certificate_key /etc/nginx/ssl/lexisflow.key;

    # index.html 所在目录
    root /var/www/lexisflow;
    index index.html;

    # gzip 压缩（HTML 体积小，但仍建议开）
    gzip on;
    gzip_types text/plain text/css application/json application/javascript;
    gzip_min_length 1024;

    # --------------------------------------------------
    # API 反代到后端 Go 服务（docker-compose 中 app 容器监听 8081）
    # --------------------------------------------------
    location /api/ {
        proxy_pass http://127.0.0.1:8081;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 5s;
        proxy_read_timeout 30s;
    }

    # --------------------------------------------------
    # index.html：明确不缓存
    # 必须放在 / 之前，nginx 用精确匹配（=）优先级最高
    # --------------------------------------------------
    location = /index.html {
        add_header Cache-Control "no-cache, must-revalidate" always;
    }

    location = / {
        add_header Cache-Control "no-cache, must-revalidate" always;
        try_files /index.html =404;
    }

    # --------------------------------------------------
    # SPA fallback：所有未命中路径回退到 index.html
    # React Router BrowserRouter 刷新 /posts/123 时由这里兜底
    # --------------------------------------------------
    location / {
        try_files $uri $uri/ /index.html;
    }

    # --------------------------------------------------
    # 静态资源已迁移到 CDN，本地不再服务
    # 如有少量遗留资源（如 robots.txt）需本地服务，单独 location 处理
    # --------------------------------------------------
    # location = /robots.txt {
    #     try_files $uri =404;
    # }
}

# HTTP → HTTPS 跳转
server {
    listen 80;
    server_name lexisflow.example.com;
    return 301 https://$host$request_uri;
}
```

### 5.2 配置要点说明

1. **`location` 匹配优先级**：`=`（精确）> `^~`（前缀）> 正则 > `/`（通配）。`/api/` 是前缀匹配，比 `/` 长，会优先匹配，无需额外处理。
2. **`try_files $uri $uri/ /index.html`**：先尝试文件 → 再尝试目录 → 都没有就回退到 index.html，是 SPA 的标准兜底模式。
3. **`index.html` 不缓存**：每次请求都拉最新 HTML，HTML 里引用的是最新 hash 的 JS/CSS URL，资源更新靠 URL 变化带动。
4. **API 反代超时**：`proxy_connect_timeout 5s` 防止后端挂起时 nginx worker 阻塞；`proxy_read_timeout 30s` 给后端业务逻辑留时间。
5. **不配置 `location /assets/`**：静态资源已上 CDN，浏览器从 `https://cdn.example.com/assets/` 拉取，不会请求香港服务器的 `/assets/`，nginx 无需配置。
6. **健康检查**：后端 `/api/health` 由 docker-compose 内部 healthcheck 处理，nginx 不重复探活。

### 5.3 部署 index.html 的目录权限

```bash
# 香港服务器一次性配置
sudo mkdir -p /var/www/lexisflow
sudo chown -R $USER:$USER /var/www/lexisflow
# 之后 scp 上传即可，无需 sudo
```

---

## 6. 待决策问题

请主人在动手实施前确认以下问题：

1. **ICP 备案主体**：是否能用大陆身份证 / 大陆企业主体完成 `cdn.example.com` 的备案？
   - 如果可以 → 走方案 A/B/C（推荐 A 腾讯云）。
   - 如果不行 → 走方案 D（Cloudflare + 直连香港）。

2. **CDN 服务商选型**：
   - [ ] 阿里云 OSS + CDN
   - [ ] 腾讯云 COS + CDN（推荐，免费额度最友好）
   - [ ] 七牛云 Kodo + CDN
   - [ ] Cloudflare（不备案方案）

3. **CDN 域名**：实际用哪个子域名？建议 `cdn.<主域名>`（如 `cdn.lecspace.com`）。

4. **上传工具偏好**：
   - [ ] 命令行单二进制（ossutil / coscli / qshell），与现有 Makefile 风格契合
   - [ ] npm SDK 脚本（`scripts/upload-to-cdn.mjs`），完全用 Node 工具链

5. **是否同意把 `public/` 下的 favicon.svg / icons.svg 一并传 CDN**：
   - 推荐：是。否则浏览器从 CDN 拉 favicon 会 404。
   - 反例：若想让 favicon 也走香港服务器，需在 vite.config.ts 用 `transformIndexHtml` 钩子改写 favicon 路径，复杂度上升。

6. **发布流程触发方式**：
   - [ ] 本地 `make frontend-deploy` 手动执行
   - [ ] GitHub Actions 自动发布（push 到 main 触发）
   - [ ] 其他 CI

---

## 7. 风险与注意事项

| 风险 | 影响 | 缓解措施 |
|------|------|----------|
| CDN 域名未备案 | CDN 服务商拒绝接入 | 备案是前置条件，必须先解决 |
| index.html 引用的资源 CDN 上未传齐 | 首屏白屏，控制台 404 | 上传脚本必须覆盖 `dist/` 下所有非 HTML 文件 |
| CDN 缓存未刷新 | 发布后用户看到旧资源 | 文件名带 hash 已天然解决；如需强制刷新，CDN 控制台有刷新 URL 工具 |
| 香港 nginx 配置遗漏 try_files | 刷新 SPA 子路由 404 | 部署后用 `curl -I https://domain/posts/123` 验证返回 200 |
| index.html 被缓存 | 发布后用户看到旧 HTML 拉旧资源 URL | nginx 加 `Cache-Control: no-cache`；CDN 不要缓存 HTML |
| CDN 源站配错回源 | 静态资源 403/404 | 上传后用浏览器 devtools 验证资源可访问 |
| 工程依赖 OSS/COS 凭据泄露 | 严重安全事故 | AK/SK 不入 git，用环境变量或 `~/.coscli/config.yaml`（在 home 目录） |

---

## 8. 实施清单（决策后用）

主人确认上述决策后，按以下清单逐步实施：

- [ ] 1. 完成 CDN 域名 ICP 备案（如选备案方案）
- [ ] 2. 开通 CDN 服务商账号，创建 bucket（如 `lexisflow-cdn`）
- [ ] 3. 配置 CDN 加速域名（如 `cdn.example.com`），CNAME 解析到 CDN 厂商提供的地址
- [ ] 4. 安装上传工具（coscli / ossutil / qshell），配置 AK/SK
- [ ] 5. 修改 `frontend/vite.config.ts` 加 `base` 配置，新增 `.env.production`
- [ ] 6. 在 `frontend/.gitignore` 中追加 `.env.production`（如含敏感信息）
- [ ] 7. 在根目录 `Makefile` 追加 `frontend-deploy` 系列目标
- [ ] 8. 在香港服务器配置 nginx（参考第 5 节）
- [ ] 9. 在香港服务器创建 `/var/www/lexisflow` 目录并配置权限
- [ ] 10. 首次执行 `make frontend-deploy`，浏览器验证首屏加载、SPA 路由刷新、API 调用正常
- [ ] 11. 配置 CDN 控制台缓存规则（HTML 不缓存、assets 1 年、图片 30 天）

---

## 附录 A：参考资料

- Vite `base` 配置：https://vite.dev/config/shared-options.html#base
- Vite 构建产物结构：https://vite.dev/guide/build.html
- 阿里云 OSS ossutil：https://help.aliyun.com/zh/oss/developer-reference/ossutil
- 腾讯云 COS coscli：https://cloud.tencent.com/document/product/436/63143
- 七牛云 qshell：https://developer.qiniu.com/kodo/1302/qshell
- 工信部 ICP 备案：https://beian.miit.gov.cn/
