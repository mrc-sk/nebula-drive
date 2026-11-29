using System;
using System.ComponentModel;
using System.Drawing;
using System.Threading.Tasks;
using System.Windows.Forms;
using NebulaDrive.Controls.Runtime;

namespace NebulaDrive.Controls.WinForms
{
    /// <summary>
    /// NebulaDrive 端点按钮。拖到 WinForm 设计器后，在「属性 / NebulaDrive」里填端点与配置，
    /// 运行时点击即调用模块端点，并把返回值按 ValuePath 显示为按钮文本。
    /// 前缀 Ndb 避免与系统 Button 撞名。
    /// </summary>
    [ToolboxItem(true)]
    [ToolboxBitmap(typeof(NdbButton), "NdbButton.bmp")]
    [Description("NebulaDrive 端点按钮：点击调用网盘模块端点并显示返回值。")]
    public class NdbButton : Button
    {
        private NdbConfig _config = new NdbConfig();

        [Category("NebulaDrive")]
        [Description("完整配置 JSON。与下面的单项属性二选一，单项属性优先。")]
        [DefaultValue(null)]
        [Browsable(true)]
        public string ConfigJson
        {
            get { return _configJson; }
            set
            {
                _configJson = value;
                try
                {
                    if (!string.IsNullOrWhiteSpace(value))
                        _config = Newtonsoft.Json.JsonConvert.DeserializeObject<NdbConfig>(value) ?? new NdbConfig();
                }
                catch { /* 设计期输入不完整时忽略 */ }
            }
        }
        private string _configJson;

        [Category("NebulaDrive")] public string Endpoint { get { return _config.Endpoint; } set { _config.Endpoint = value; } }
        [Category("NebulaDrive")] public string Module { get { return _config.Module; } set { _config.Module = value; } }
        [Category("NebulaDrive")] public string AuthMode { get { return _config.AuthMode; } set { _config.AuthMode = value; } }
        [Category("NebulaDrive")] public string OtToken { get { return _config.OtToken; } set { _config.OtToken = value; } }
        [Category("NebulaDrive")] public string BearerToken { get { return _config.BearerToken; } set { _config.BearerToken = value; } }
        [Category("NebulaDrive")] public string Method { get { return _config.Method; } set { _config.Method = value; } }
        [Category("NebulaDrive")] public string BodyJson { get { return _config.BodyJson; } set { _config.BodyJson = value; } }
        [Category("NebulaDrive")] public string ValuePath { get { return _config.ValuePath; } set { _config.ValuePath = value; } }
        [Category("NebulaDrive")]
        [Description("设计一个测试值，不连端点时直接显示，便于预览。")]
        public string DesignValue { get; set; }

        public NdbButton()
        {
            if (!IsInDesignMode) this.Text = "NdbButton";
            this.Click += NdbButton_Click;
        }

        protected override void OnPaint(PaintEventArgs pevent)
        {
            base.OnPaint(pevent);
            if (IsInDesignMode && !string.IsNullOrEmpty(DesignValue))
                TextRenderer.DrawText(pevent.Graphics, DesignValue, Font, ClientRectangle, ForeColor,
                    TextFormatFlags.HorizontalCenter | TextFormatFlags.VerticalCenter);
        }

        private bool IsInDesignMode
        {
            get { return LicenseManager.UsageMode == System.ComponentModel.LicenseUsageMode.Designtime || DesignMode; }
        }

        private async void NdbButton_Click(object sender, EventArgs e)
        {
            if (IsInDesignMode || string.IsNullOrWhiteSpace(_config.Endpoint) || string.IsNullOrWhiteSpace(_config.Module))
            {
                OnNdbResult(new NdbCallEventArgs(false, "未配置 Endpoint / Module"));
                return;
            }

            this.Enabled = false;
            var old = this.Text;
            try
            {
                this.Text = "…";
                using (var client = _config.CreateClient())
                {
                    Newtonsoft.Json.Linq.JObject res;
                    if (string.Equals(_config.Method, "POST", StringComparison.OrdinalIgnoreCase))
                    {
                        var body = Newtonsoft.Json.Linq.JObject.Parse(string.IsNullOrWhiteSpace(_config.BodyJson) ? "{}" : _config.BodyJson);
                        res = (await client.PostAsync(_config.Module, body, _config.Query)).Value;
                    }
                    else
                    {
                        res = (await client.GetAsync(_config.Module, _config.Query)).Value;
                    }
                    var value = NdbConfig.ResolveValue(res, _config.ValuePath) ?? _config.FallbackText;
                    this.Text = value;
                    OnNdbResult(new NdbCallEventArgs(true, value));
                }
            }
            catch (Exception ex)
            {
                this.Text = old;
                OnNdbResult(new NdbCallEventArgs(false, ex.Message));
            }
            finally { this.Enabled = true; }
        }

        /// <summary>调用完成事件，宿主可订阅做联动。</summary>
        public event EventHandler<NdbCallEventArgs> NdbResult;
        private void OnNdbResult(NdbCallEventArgs args) { var h = NdbResult; if (h != null) h(this, args); }
    }
}
