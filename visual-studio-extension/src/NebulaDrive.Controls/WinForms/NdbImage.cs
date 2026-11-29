using System;
using System.ComponentModel;
using System.Drawing;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using System.Windows.Forms;
using NebulaDrive.Controls.Runtime;

namespace NebulaDrive.Controls.WinForms
{
    /// <summary>
    /// NebulaDrive 端点图片。设计期显示占位；运行时按 ImagePath 取图；
    /// LiveStream=true 时用 SSE 实时刷新（服务端持续推 data:base64 帧）。
    /// </summary>
    [ToolboxItem(true)]
    [Description("NebulaDrive 端点图片：从网盘端点加载图片，支持服务端实时推流。")]
    public class NdbImage : PictureBox
    {
        private NdbConfig _config = new NdbConfig();
        private CancellationTokenSource _streamCts;
        private bool _firstLoadDone;

        [Category("NebulaDrive")] public string Endpoint { get { return _config.Endpoint; } set { _config.Endpoint = value; } }
        [Category("NebulaDrive")] public string AuthMode { get { return _config.AuthMode; } set { _config.AuthMode = value; } }
        [Category("NebulaDrive")] public string OtToken { get { return _config.OtToken; } set { _config.OtToken = value; } }
        [Category("NebulaDrive")] public string BearerToken { get { return _config.BearerToken; } set { _config.BearerToken = value; } }
        [Category("NebulaDrive")] public string ImagePath { get { return _config.ImagePath; } set { _config.ImagePath = value; } }
        [Category("NebulaDrive")] public bool LiveStream { get { return _config.LiveStream; } set { _config.LiveStream = value; } }
        [Category("NebulaDrive")] public bool AutoLoad { get; set; } = true;
        [Category("NebulaDrive")] public string PlaceholderText { get; set; } = "NdbImage";

        public NdbImage()
        {
            this.SizeMode = PictureBoxSizeMode.Zoom;
            this.HandleCreated += NdbImage_HandleCreated;
            this.Disposed += NdbImage_Disposed;
        }

        private async void NdbImage_HandleCreated(object sender, EventArgs e)
        {
            if (_firstLoadDone || LicenseManager.UsageMode == System.ComponentModel.LicenseUsageMode.Designtime) return;
            _firstLoadDone = true;
            if (!AutoLoad) return;
            await LoadImageAsync();
            if (LiveStream) StartStream();
        }

        /// <summary>主动加载一帧。</summary>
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

        /// <summary>开始实时流；重复调用会先停掉旧的。</summary>
        public void StartStream()
        {
            StopStream();
            _streamCts = new CancellationTokenSource();
            var token = _streamCts.Token;
            Task.Run(async () =>
            {
                using (var client = _config.CreateClient())
                {
                    try
                    {
                        await client.StreamImagesAsync(_config.ImagePath, frame => ApplyFrameAsync(frame), token).ConfigureAwait(false);
                    }
                    catch (OperationCanceledException) { }
                    catch { /* 断流后不崩宿主 */ }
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
                using (var ms = new MemoryStream(bytes))
                {
                    var img = Image.FromStream(ms);
                    var copy = new Bitmap(img);
                    var old = this.Image;
                    this.Image = copy;
                    if (old != null) old.Dispose();
                }
            }
            catch { /* 非法帧忽略 */ }
        }

        private void ApplyFrameAsync(byte[] bytes)
        {
            if (InvokeRequired) { try { BeginInvoke((Action)(() => ApplyFrame(bytes))); } catch { } }
            else ApplyFrame(bytes);
        }

        private void NdbImage_Disposed(object sender, EventArgs e) { StopStream(); }
    }
}
