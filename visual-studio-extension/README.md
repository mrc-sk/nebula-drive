# NebulaDrive Visual Studio 扩展

> 这是 **Visual Studio** 扩展（.vsix），不是 VS Code 扩展。
> 装好后在设计器里拖 `Ndb*` 控件，配置网盘端点 / OT 令牌 / 登录，即可调用模块并实时显示图片。

## 交付物

`artifacts/NebulaDrive.vsix` — 可直接双击安装，或在 VS 里「扩展 → 管理扩展 → 从文件安装」。

支持 **Visual Studio 2019 / 2022**（16.0–18.0），宿主 .NET Framework 4.7.2。
控件库同时产出 **net472 / net6.0-windows / net8.0-windows / net10.0-windows**，WinForm 与 WPF 双设计器可用。

### 为什么不做 WinUI 3
WinUI 3 的 XAML 设计器不支持传统工具箱拖拽控件（无 `ToolboxItem` 机制），无法复用这套 `Ndb*` 控件。
按需求，WinUI 3 走独立扩展，不在本包内。

## 安装

1. 双击 `artifacts/NebulaDrive.vsix`，按提示安装到 VS 2019/2022。
2. 重启 VS。
3. 「视图 → 其他窗口 → NebulaDrive 端点面板」打开侧面板（首次加载 Package 也会自动弹出）。

## 侧面板能做什么

| 区域 | 功能 |
|---|---|
| 端点 | 填网盘根地址，默认 `http://localhost:5212` |
| 鉴权 | `none` / `bearer`（登录取 Token）/ `ot`（OT 令牌，还有「申请 OT 令牌」按钮）|
| 模块 | 填以 `/` 开头的路径，`GET`/`POST` 测试调用，显示 JSON 响应 |
| Ping | `GET /api/health` 连通性校验 |
| 实时图片 | 填 SSE 路径（如 `/ot/stream`），开始推流后逐帧显示 |
| 复制配置 | 生成 `ConfigJson`，粘到设计器里任一 `Ndb*` 控件的同名属性 |

## 设计器控件

控件统一带 `Ndb` 前缀，避免与系统控件重名：

| 控件 | WinForm | WPF | 说明 |
|---|---|---|---|
| `NdbButton` | ✓ | ✓ | 点击调用端点，按 `ValuePath` 把返回值显示为按钮文本 |
| `NdbImage` | ✓ | ✓ | 按 `ImagePath` 取图；`LiveStream=true` 走 SSE 实时刷新 |

属性面板（「NebulaDrive」分类）里可填：`Endpoint` / `Module` / `AuthMode` / `OtToken` /
`BearerToken` / `Method` / `BodyJson` / `ValuePath` / `ImagePath` / `LiveStream`。
也可直接把侧面板「复制配置」的 JSON 粘到 `ConfigJson`。

## 从源码构建

```powershell
powershell -ExecutionPolicy Bypass -File build.ps1
```

步骤：编译控件库（4 目标）→ 编译 VSIX 本体（net472）→ `tools/pack_vsix.py` 封包。
纯 CLI，不需要 Visual Studio IDE；只需要 .NET SDK（本机 6/8/10 均可）。

### 目录结构
```
visual-studio-extension/
├── artifacts/NebulaDrive.vsix        # 交付物
├── build.ps1                         # 一键构建
├── src/
│   ├── NebulaDrive.Controls/         # 控件库（多目标 + WinForm/WPF）
│   │   ├── Runtime/                  # NdbClient（HTTP/OT/登录/SSE）、NdbConfig
│   │   ├── WinForms/NdbButton/NdbImage
│   │   └── Wpf/NdbButton/NdbImage
│   └── NebulaDrive.Vsix/             # VSIX 本体（net472）
│       ├── NebulaDrivePackage.cs     # 入口 + ToolWindow 注册
│       ├── NebulaPanelControl.xaml   # 侧面板 UI
│       └── source.extension.vsixmanifest
└── tools/pack_vsix.py                # VSIX 封包
```

## 与网盘服务端的配合

侧面板「申请 OT 令牌」调用 `POST /api/ot/create`，实时图片走 SSE。
这两个端点由网盘后端的 OT 模块提供（见任务 #23）；未启用 OT 时，
可填入已有令牌或选择 `bearer`，控件本身仍可独立工作。

## 许可

AGPL-3.0-or-later（与 NebulaDrive 主项目一致）。
