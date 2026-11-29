using System;
using System.ComponentModel;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using NebulaDrive.Controls.Runtime;

namespace NebulaDrive.Controls.Wpf
{
    /// <summary>
    /// NebulaDrive 端点按钮（WPF 版）。与 WinForm 版共享 Runtime 配置/客户端。
    /// 点击调用模块端点，按 ValuePath 更新 Content。
    /// </summary>
    [ToolboxItem(true)]
    [Description("NebulaDrive 端点按钮：点击调用网盘模块端点并显示返回值。")]
    public class NdbButton : Button
    {
        private NdbConfig _config = new NdbConfig();

        [Category("NebulaDrive")] public string Endpoint { get { return _config.Endpoint; } set { _config.Endpoint = value; } }
        [Category("NebulaDrive")] public string Module { get { return _config.Module; } set { _config.Module = value; } }
        [Category("NebulaDrive")] public string AuthMode { get { return _config.AuthMode; } set { _config.AuthMode = value; } }
        [Category("NebulaDrive")] public string OtToken { get { return _config.OtToken; } set { _config.OtToken = value; } }
        [Category("NebulaDrive")] public string BearerToken { get { return _config.BearerToken; } set { _config.BearerToken = value; } }
        [Category("NebulaDrive")] public string Method { get { return _config.Method; } set { _config.Method = value; } }
        [Category("NebulaDrive")] public string BodyJson { get { return _config.BodyJson; } set { _config.BodyJson = value; } }
        [Category("NebulaDrive")] public string ValuePath { get { return _config.ValuePath; } set { _config.ValuePath = value; } }
        [Category("NebulaDrive")] public string DesignValue { get; set; }

        static NdbButton()
        {
            DefaultStyleKeyProperty.OverrideMetadata(typeof(NdbButton), new FrameworkPropertyMetadata(typeof(NdbButton)));
        }

        public NdbButton()
        {
            this.Click += NdbButton_Click;
            Loaded += (s, e) => { if (Content == null || string.IsNullOrEmpty(Content.ToString())) Content = "NdbButton"; };
        }

        private async void NdbButton_Click(object sender, RoutedEventArgs e)
        {
            if (string.IsNullOrWhiteSpace(_config.Endpoint) || string.IsNullOrWhiteSpace(_config.Module))
            {
                NdbResult?.Invoke(this, new NdbCallEventArgs(false, "未配置 Endpoint / Module"));
                return;
            }
            var old = Content;
            try
            {
                this.IsEnabled = false;
                Content = "…";
                using (var client = _config.CreateClient())
                {
                    Newtonsoft.Json.Linq.JObject res;
                    if (string.Equals(_config.Method, "POST", StringComparison.OrdinalIgnoreCase))
                    {
                        var body = Newtonsoft.Json.Linq.JObject.Parse(string.IsNullOrWhiteSpace(_config.BodyJson) ? "{}" : _config.BodyJson);
                        res = (await client.PostAsync(_config.Module, body, _config.Query)).Value;
                    }
                    else res = (await client.GetAsync(_config.Module, _config.Query)).Value;
                    var value = NdbConfig.ResolveValue(res, _config.ValuePath) ?? _config.FallbackText;
                    Content = value;
                    NdbResult?.Invoke(this, new NdbCallEventArgs(true, value));
                }
            }
            catch (Exception ex)
            {
                Content = old;
                NdbResult?.Invoke(this, new NdbCallEventArgs(false, ex.Message));
            }
            finally { this.IsEnabled = true; }
        }

        public event EventHandler<NdbCallEventArgs> NdbResult;
    }
}
