using System;
using System.ComponentModel;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using NebulaDrive.Controls.Runtime;

namespace NebulaDrive.Controls.Wpf
{
    /// <summary>
    /// NebulaDrive 端点图片（WPF 版）。从端点加载图片字节，支持 SSE 实时帧。
    /// 用 WPF Image 呈现，避免依赖 WinForm 的 System.Drawing。
    /// </summary>
    [ToolboxItem(true)]
    [Description("NebulaDrive 端点图片：从网盘端点加载图片，支持服务端实时推流。")]
    public class NdbImage : Image
    {
        private NdbConfig _config = new NdbConfig();
        private CancellationTokenSource _streamCts;

        [Category("NebulaDrive")] public string Endpoint { get { return _config.Endpoint; } set { _config.Endpoint = value; } }
        [Category("NebulaDrive")] public string AuthMode { get { return _config.AuthMode; } set { _config.AuthMode = value; } }
        [Category("NebulaDrive")] public string OtToken { get { return _config.OtToken; } set { _config.OtToken = value; } }
        [Category("NebulaDrive")] public string BearerToken { get { return _config.BearerToken; } set { _config.BearerToken = value; } }
        [Category("NebulaDrive")] public string ImagePath { get { return _config.ImagePath; } set { _config.ImagePath = value; } }
        [Category("NebulaDrive")] public bool LiveStream { get { return _config.LiveStream; } set { _config.LiveStream = value; } }
        [Category("NebulaDrive")] public bool AutoLoad { get; set; } = true;

        static NdbImage() { DefaultStyleKeyProperty.OverrideMetadata(typeof(NdbImage), new FrameworkPropertyMetadata(typeof(NdbImage))); }

        public NdbImage()
        {
            this.Stretch = Stretch.Uniform;
            Loaded += NdbImage_Loaded;
            Unloaded += (s, e) => StopStream();
        }

        private async void NdbImage_Loaded(object sender, RoutedEventArgs e)
        {
            if (!AutoLoad) return;
            await LoadImageAsync();
            if (LiveStream) StartStream();
        }

        public async Task<bool> LoadImageAsync(CancellationToken ct = default)
        {
            if (string.IsNullOrWhiteSpace(_config.ImagePath)) return false;
            using (var client = _config.CreateClient())
            {
                var res = await client.GetImageAsync(_config.ImagePath, ct).ConfigureAwait(false);
                if (!res.Ok || res.Value == null) return false;
                ApplyFrame(res.Value);
                return true;
            }
        }

        public void StartStream()
        {
            StopStream();
            _streamCts = new CancellationTokenSource();
            var token = _streamCts.Token;
            Task.Run(async () =>
            {
                using (var client = _config.CreateClient())
                {
                    try { await client.StreamImagesAsync(_config.ImagePath, ApplyFrameAsync, token).ConfigureAwait(false); }
                    catch (OperationCanceledException) { }
                    catch { }
                }
            }, token);
        }

        public void StopStream()
        {
            if (_streamCts != null) { try { _streamCts.Cancel(); } catch { } _streamCts.Dispose(); _streamCts = null; }
        }

        private void ApplyFrame(byte[] bytes)
        {
            try
            {
                var bmp = new BitmapImage();
                using (var ms = new MemoryStream(bytes))
                {
                    bmp.BeginInit();
                    bmp.CacheOption = BitmapCacheOption.OnLoad;
                    bmp.StreamSource = ms;
                    bmp.EndInit();
                    bmp.Freeze();
                }
                this.Source = bmp;
            }
            catch { }
        }

        private void ApplyFrameAsync(byte[] bytes)
        {
            if (!Dispatcher.CheckAccess()) { try { Dispatcher.BeginInvoke((Action)(() => ApplyFrame(bytes))); } catch { } }
            else ApplyFrame(bytes);
        }
    }
}
