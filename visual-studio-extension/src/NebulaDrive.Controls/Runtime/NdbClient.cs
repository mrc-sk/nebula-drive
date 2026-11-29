using System;
using System.Collections.Generic;
using System.IO;
using System.Net;
using System.Net.Http;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;

namespace NebulaDrive.Controls.Runtime
{
    /// <summary>
    /// NebulaDrive 端点客户端。控件与侧面板共用同一个实例。
    /// 支持三种鉴权：匿名、登录态（Bearer JWT）、OT 令牌（?ot= 或 X-Nebula-OT 头）。
    /// 所有网络调用都走这里，便于统一超时、重试与错误处理。
    /// </summary>
    public sealed class NdbClient : IDisposable
    {
        private readonly HttpClient _http;
        private readonly SemaphoreSlim _gate = new SemaphoreSlim(1, 1);

        public NdbClient() : this(null) { }

        public NdbClient(HttpMessageHandler handler)
        {
            _http = handler == null
                ? new HttpClient(new HttpClientHandler { AutomaticDecompression = DecompressionMethods.GZip | DecompressionMethods.Deflate })
                : new HttpClient(handler);
            _http.Timeout = TimeSpan.FromSeconds(30);
        }

        /// <summary>网盘根端点，例如 http://localhost:5212 </summary>
        public string Endpoint { get; set; }

        /// <summary>登录态 JWT（可选）</summary>
        public string BearerToken { get; set; }

        /// <summary>OT 令牌（可选），形如 ot_xxx</summary>
        public string OtToken { get; set; }

        /// <summary>请求超时</summary>
        public TimeSpan Timeout
        {
            get { return _http.Timeout; }
            set { _http.Timeout = value; }
        }

        /// <summary>一次性校验端点连通性：GET {endpoint}/api/health</summary>
        public async Task<NdbResult<JObject>> PingAsync(CancellationToken ct = default)
        {
            return await SendJsonAsync(HttpMethod.Get, "/api/health", null, ct).ConfigureAwait(false);
        }

        /// <summary>登录，取回 token 写入 BearerToken。POST {endpoint}/api/auth/login</summary>
        public async Task<NdbResult<JObject>> LoginAsync(string user, string password, CancellationToken ct = default)
        {
            // 后端 loginReq 字段名是 userName（大小写敏感），不是 username。
            var body = new JObject { ["userName"] = user, ["password"] = password };
            var res = await SendJsonAsync(HttpMethod.Post, "/api/auth/login", body, ct).ConfigureAwait(false);
            if (res.Ok)
            {
                var data = res.Value?["data"] as JObject ?? res.Value;
                var tok = data?["token"]?.ToString() ?? data?["accessToken"]?.ToString();
                if (!string.IsNullOrEmpty(tok)) BearerToken = tok;
            }
            return res;
        }

        /// <summary>调用任意模块端点（GET）。path 以 / 开头。</summary>
        public async Task<NdbResult<JObject>> GetAsync(string path, IDictionary<string, string> query = null, CancellationToken ct = default)
        {
            var full = BuildPath(path, query);
            return await SendJsonAsync(HttpMethod.Get, full, null, ct).ConfigureAwait(false);
        }

        /// <summary>调用任意模块端点（POST JSON）。</summary>
        public async Task<NdbResult<JObject>> PostAsync(string path, JObject body, IDictionary<string, string> query = null, CancellationToken ct = default)
        {
            var full = BuildPath(path, query);
            return await SendJsonAsync(HttpMethod.Post, full, body, ct).ConfigureAwait(false);
        }

        /// <summary>取图片字节，供 NdbImage 控件加载。path 可以是 /api/file/xxx/thumb 或完整 URL。</summary>
        public async Task<NdbResult<byte[]>> GetImageAsync(string pathOrUrl, CancellationToken ct = default)
        {
            try
            {
                var uri = BuildAbsolute(pathOrUrl, null);
                using (var req = new HttpRequestMessage(HttpMethod.Get, uri))
                {
                    ApplyAuth(req);
                    var resp = await _http.SendAsync(req, HttpCompletionOption.ResponseContentRead, ct).ConfigureAwait(false);
                    var bytes = await resp.Content.ReadAsByteArrayAsync().ConfigureAwait(false);
                    if (!resp.IsSuccessStatusCode)
                        return NdbResult<byte[]>.Fail((int)resp.StatusCode, "HTTP " + (int)resp.StatusCode + " " + resp.ReasonPhrase);
                    return NdbResult<byte[]>.Success(bytes);
                }
            }
            catch (OperationCanceledException) { throw; }
            catch (Exception ex) { return NdbResult<byte[]>.Fail(-1, ex.Message); }
        }

        /// <summary>
        /// 实时图片流：逐帧回调。优先使用 SSE（text/event-stream），解析 data: 行的 base64 或 URL。
        /// 服务端只要持续写 data:&lt;base64或URL&gt;\n\n 即可被这里接收。
        /// </summary>
        public async Task StreamImagesAsync(string path, Action<byte[]> onFrame, CancellationToken ct)
        {
            var uri = BuildAbsolute(path, null);
            using (var req = new HttpRequestMessage(HttpMethod.Get, uri))
            {
                req.Headers.Accept.Add(new System.Net.Http.Headers.MediaTypeWithQualityHeaderValue("text/event-stream"));
                ApplyAuth(req);
                using (var resp = await _http.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, ct).ConfigureAwait(false))
                {
                    resp.EnsureSuccessStatusCode();
                    using (var stream = await resp.Content.ReadAsStreamAsync().ConfigureAwait(false))
                    using (var reader = new StreamReader(stream, Encoding.UTF8))
                    {
                        string line;
                        while ((line = await reader.ReadLineAsync().ConfigureAwait(false)) != null)
                        {
                            ct.ThrowIfCancellationRequested();
                            if (!line.StartsWith("data:", StringComparison.OrdinalIgnoreCase)) continue;
                            var payload = line.Substring(5).Trim();
                            if (string.IsNullOrEmpty(payload)) continue;
                            byte[] frame = null;
                            if (payload.StartsWith("data:image", StringComparison.OrdinalIgnoreCase))
                            {
                                var comma = payload.IndexOf(',');
                                if (comma > 0) payload = payload.Substring(comma + 1);
                            }
                            try { frame = Convert.FromBase64String(payload); }
                            catch { /* 非 base64，当作 URL 再取一次 */ }
                            if (frame != null) onFrame(frame);
                            else
                            {
                                var img = await GetImageAsync(payload, ct).ConfigureAwait(false);
                                if (img.Ok) onFrame(img.Value);
                            }
                        }
                    }
                }
            }
        }

        private async Task<NdbResult<JObject>> SendJsonAsync(HttpMethod method, string pathOrUrl, JObject body, CancellationToken ct)
        {
            try
            {
                var uri = BuildAbsolute(pathOrUrl, null);
                using (var req = new HttpRequestMessage(method, uri))
                {
                    ApplyAuth(req);
                    if (body != null)
                    {
                        var json = body.ToString(Formatting.None);
                        req.Content = new StringContent(json, Encoding.UTF8, "application/json");
                    }
                    var resp = await _http.SendAsync(req, HttpCompletionOption.ResponseContentRead, ct).ConfigureAwait(false);
                    var text = await resp.Content.ReadAsStringAsync().ConfigureAwait(false);
                    JObject parsed = null;
                    if (!string.IsNullOrWhiteSpace(text))
                    {
                        try { parsed = JObject.Parse(text); }
                        catch { parsed = null; }
                    }
                    if (!resp.IsSuccessStatusCode)
                        return NdbResult<JObject>.Fail((int)resp.StatusCode,
                            string.IsNullOrWhiteSpace(text) ? "HTTP " + (int)resp.StatusCode : text);
                    return NdbResult<JObject>.Success(parsed ?? new JObject());
                }
            }
            catch (OperationCanceledException) { throw; }
            catch (Exception ex) { return NdbResult<JObject>.Fail(-1, ex.Message); }
        }

        private void ApplyAuth(HttpRequestMessage req)
        {
            if (!string.IsNullOrEmpty(BearerToken))
                req.Headers.Authorization = new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer", BearerToken);
            if (!string.IsNullOrEmpty(OtToken))
                req.Headers.TryAddWithoutValidation("X-Nebula-OT", OtToken);
        }

        private string BuildPath(string path, IDictionary<string, string> query)
        {
            if (string.IsNullOrEmpty(path)) path = "/";
            if (!path.StartsWith("/")) path = "/" + path;
            if (query == null || query.Count == 0) return path;
            var sb = new StringBuilder(path);
            sb.Append(path.Contains("?") ? "&" : "?");
            bool first = true;
            foreach (var kv in query)
            {
                if (!first) sb.Append('&');
                first = false;
                sb.Append(Uri.EscapeDataString(kv.Key)).Append('=').Append(Uri.EscapeDataString(kv.Value ?? string.Empty));
            }
            return sb.ToString();
        }

        private Uri BuildAbsolute(string pathOrUrl, IDictionary<string, string> query)
        {
            string path = BuildPath(pathOrUrl, query);
            if (Uri.TryCreate(path, UriKind.Absolute, out var absolute)) return absolute;
            var ep = string.IsNullOrEmpty(Endpoint) ? "http://localhost:5212" : Endpoint.TrimEnd('/');
            return new Uri(ep + path);
        }

        public void Dispose()
        {
            _http.Dispose();
            _gate.Dispose();
        }
    }

    /// <summary>统一的调用结果，避免控件层到处 try/catch。</summary>
    public sealed class NdbResult<T>
    {
        public bool Ok { get; private set; }
        public int Status { get; private set; }
        public string Error { get; private set; }
        public T Value { get; private set; }

        public static NdbResult<T> Success(T value) { return new NdbResult<T> { Ok = true, Status = 200, Value = value }; }
        public static NdbResult<T> Fail(int status, string error) { return new NdbResult<T> { Ok = false, Status = status, Error = error }; }
    }
}
