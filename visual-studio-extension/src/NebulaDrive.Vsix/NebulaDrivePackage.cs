using System;
using System.ComponentModel.Design;
using System.Runtime.InteropServices;
using System.Threading;
using Microsoft.VisualStudio.Shell;
using Microsoft.VisualStudio.Shell.Interop;
using Task = System.Threading.Tasks.Task;

namespace NebulaDrive.Vsix
{
    /// <summary>
    /// Visual Studio 扩展入口。注册：
    /// - 「视图 → 其他窗口 → NebulaDrive 端点面板」ToolWindow（侧面板，输入端点的地方）
    /// - 「工具 → NebulaDrive 端点面板」菜单命令（同一个窗口）
    /// 所有 UI 用 WPF，宿主 net472。
    /// </summary>
    [PackageRegistration(UseManagedResourcesOnly = true, AllowsBackgroundLoading = true)]
    [Guid(NebulaDrivePackage.PackageGuidString)]
    // 纯托管注册 ToolWindow：出现在「视图 → 其他窗口 → NebulaDrive 端点面板」。
    // 不依赖 VSCT/.cto 资源，保证在没有 VS SDK 资源工具链的环境也能封出可装载的 VSIX。
    [ProvideToolWindow(typeof(NebulaToolWindow), Style = VsDockStyle.Tabbed, Window = "3ae79031-e1bc-11d0-8f20-00805f2cd064")]
    public sealed class NebulaDrivePackage : AsyncPackage
    {
        public const string PackageGuidString = "b6a2d1e4-7c33-4f8a-9e21-0d5c4b8f6a10";
        public const string CommandSetGuidString = "c13e9f20-5a7d-4e61-b832-9f4a7d2e6c81";

        protected override async Task InitializeAsync(CancellationToken cancellationToken, IProgress<ServiceProgressData> progress)
        {
            await JoinableTaskFactory.SwitchToMainThreadAsync(cancellationToken);
            // 首次加载即显示面板，确保开发者装 extension 后能立刻看到入口。
            ShowToolWindow();
        }

        private void ShowToolWindow()
        {
            var window = FindToolWindow(typeof(NebulaToolWindow), 0, true) as NebulaToolWindow;
            if (window == null || window.Frame == null) return;
            var windowFrame = (IVsWindowFrame)window.Frame;
            Microsoft.VisualStudio.ErrorHandler.ThrowOnFailure(windowFrame.Show());
        }
    }
}
