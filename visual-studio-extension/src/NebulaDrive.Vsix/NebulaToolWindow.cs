using System;
using System.Runtime.InteropServices;
using Microsoft.VisualStudio.Shell;

namespace NebulaDrive.Vsix
{
    /// <summary>端点面板的宿主窗口（ToolWindowPane）。实际 UI 在 NebulaPanelControl.xaml。</summary>
    [Guid("d4f8a2c6-1b90-4e73-8a51-2c6e9f0b3d77")]
    public sealed class NebulaToolWindow : ToolWindowPane
    {
        public NebulaToolWindow() : base(null)
        {
            Caption = "NebulaDrive 端点面板";
            Content = new NebulaPanelControl();
        }
    }
}
