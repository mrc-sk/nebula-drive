using System;

namespace NebulaDrive.Controls.Runtime
{
    /// <summary>控件调用完成事件参数，WinForm / WPF 控件共用。</summary>
    public sealed class NdbCallEventArgs : EventArgs
    {
        public bool Success { get; private set; }
        public string Value { get; private set; }
        public NdbCallEventArgs(bool success, string value) { Success = success; Value = value; }
    }
}
