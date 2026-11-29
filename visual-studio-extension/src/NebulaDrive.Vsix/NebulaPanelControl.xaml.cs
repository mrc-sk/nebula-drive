using System;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media.Imaging;
using NebulaDrive.Controls.Runtime;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;

namespace NebulaDrive.Vsix
{
    /// <summary>侧面板逻辑：配置端点、登录、OT 令牌、测试调用、实时图片预览。</summary>
    public partial class NebulaPanelControl : UserControl
    {
        private NdbClient _client;
        private CancellationTokenSource _streamCts;

        public NebulaPanelControl()
        {
            InitializeComponent();
            AuthModeBox.SelectionChanged += AuthModeBox_SelectionChanged;
            UpdateAuthVisibility();
        }

        private void AuthModeBox_SelectionChanged(object sender, SelectionChangedEventArgs e) => UpdateAuthVisibility();

        private void UpdateAuthVisibility()
        {
            var mode = (AuthModeBox.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "none";
            LoginGroup.Visibility = mode.StartsWith("bearer") ? Visibility.Visible : Visibility.Collapsed;
            OtGroup.Visibility = mode.StartsWith("ot") ? Visibility.Visible : Visibility.Collapsed;
        }

        private NdbClient BuildClient()
        {
            _client?.Dispose();
            _client = new NdbClient { Endpoint = EndpointBox.Text.Trim() };
            var mode = (AuthModeBox.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "none";
            if (mode.StartsWith("bearer") && !string.IsNullOrEmpty(Tag as string))
                _client.BearerToken = Tag as string;
            if (mode.StartsWith("ot")) _client.OtToken = OtTokenBox.Text.Trim();
            return _client;
        }

        private async void LoginBtn_Click(object sender, RoutedEventArgs e)
        {
            try
            {
                Status("登录中…");
                var client = BuildClient();
                var res = await client.LoginAsync(UserBox.Text.Trim(), PasswordBox.Password);
                if (res.Ok) { Tag = client.BearerToken; Status("登录成功，已保存 Bearer Token"); }
                else Status("登录失败：" + res.Error);
            }
            catch (Exception ex) { Status("异常：" + ex.Message); }
        }

        private async void NewOtBtn_Click(object sender, RoutedEventArgs e)
        {
            try
            {
                Status("申请 OT 令牌中…");
                var client = BuildClient();
                var res = await client.PostAsync("/api/ot/create", new JObject { ["name"] = "VS Studio", ["scopes"] = new JArray("files:read", "images:read") });
                if (res.Ok)
                {
                    var tok = NdbConfig.ResolveValue(res.Value, "data.token");
                    OtTokenBox.Text = tok ?? res.Value.ToString(Formatting.None);
                    Status("OT 令牌已填入");
                }
                else Status("申请失败：" + res.Error + "（若服务端未启用 OT，可先手动填入已有令牌）");
            }
            catch (Exception ex) { Status("异常：" + ex.Message); }
        }

        private async void PingBtn_Click(object sender, RoutedEventArgs e)
        {
            try
            {
                Status("Ping 中…");
                var res = await BuildClient().PingAsync();
                ResultBox.Text = res.Ok ? res.Value.ToString(Formatting.Indented) : res.Error;
                Status(res.Ok ? "连通" : "不通：" + res.Error);
            }
            catch (Exception ex) { Status("异常：" + ex.Message); }
        }

        private async void CallBtn_Click(object sender, RoutedEventArgs e)
        {
            try
            {
                Status("调用中…");
                var client = BuildClient();
                var path = ModuleBox.Text.Trim();
                NdbResult<JObject> res;
                if ((MethodBox.SelectedItem as ComboBoxItem)?.Content?.ToString() == "POST")
                {
                    JObject body;
                    try { body = JObject.Parse(string.IsNullOrWhiteSpace(BodyJsonBox.Text) ? "{}" : BodyJsonBox.Text); }
                    catch { body = new JObject(); }
                    res = await client.PostAsync(path, body);
                }
                else res = await client.GetAsync(path);
                ResultBox.Text = res.Ok ? res.Value.ToString(Formatting.Indented) : res.Error;
                Status(res.Ok ? "调用成功" : "调用失败：" + res.Error);
            }
            catch (Exception ex) { Status("异常：" + ex.Message); }
        }

        private void StreamStartBtn_Click(object sender, RoutedEventArgs e)
        {
            StopStream();
            _streamCts = new CancellationTokenSource();
            var token = _streamCts.Token;
            var client = BuildClient();
            Task.Run(async () =>
            {
                try
                {
                    await client.StreamImagesAsync(ImagePathBox.Text.Trim(), bytes =>
                    {
                        Dispatcher.BeginInvoke((Action)(() =>
                        {
                            try
                            {
                                var bmp = new BitmapImage();
                                using (var ms = new MemoryStream(bytes))
                                {
                                    bmp.BeginInit(); bmp.CacheOption = BitmapCacheOption.OnLoad; bmp.StreamSource = ms; bmp.EndInit(); bmp.Freeze();
                                }
                                PreviewImage.Source = bmp;
                            }
                            catch { }
                        }));
                    }, token);
                }
                catch (OperationCanceledException) { }
                catch (Exception ex) { Dispatcher.BeginInvoke((Action)(() => Status("推流结束：" + ex.Message))); }
            }, token);
            Status("推流已开始");
        }

        private void StreamStopBtn_Click(object sender, RoutedEventArgs e) { StopStream(); Status("推流已停止"); }

        private void StopStream()
        {
            if (_streamCts != null) { try { _streamCts.Cancel(); } catch { } _streamCts.Dispose(); _streamCts = null; }
        }

        private void CopyConfigBtn_Click(object sender, RoutedEventArgs e)
        {
            var cfg = new NdbConfig
            {
                Endpoint = EndpointBox.Text.Trim(),
                Module = ModuleBox.Text.Trim(),
                AuthMode = (AuthModeBox.SelectedItem as ComboBoxItem)?.Content?.ToString()?.Split(' ')[0] ?? "none",
                OtToken = OtTokenBox.Text.Trim(),
                BearerToken = Tag as string,
                Method = (MethodBox.SelectedItem as ComboBoxItem)?.Content?.ToString() ?? "GET",
                ImagePath = ImagePathBox.Text.Trim(),
                LiveStream = true,
            };
            var json = JsonConvert.SerializeObject(cfg, Formatting.Indented);
            try { Clipboard.SetText(json); Status("已复制 ConfigJson，可粘贴到控件的 ConfigJson 属性"); }
            catch { ResultBox.Text = json; Status("剪贴板不可用，配置已显示在响应框"); }
        }

        private void Status(string text) => StatusBlock.Text = text;
    }
}
