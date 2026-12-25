# LIfeCommerce Web

LIfeCommerce 电商前台：React 18 + TypeScript + Vite 5 + Tailwind 3 + zustand + axios。

## 开发

```bash
npm install
npm run dev      # http://localhost:5173，/api 代理到 http://localhost:8080
```

## 构建

```bash
npm run build    # 产物输出到 dist/
```

## Docker 部署

先执行 `npm run build`，然后在项目根目录运行 `docker compose up -d --build`。
Nginx 托管 `dist/` 静态资源，并把 `/api/` 反向代理到后端 `app:8080`，访问 `http://localhost:3000`。
