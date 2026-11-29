using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;

namespace NebulaDrive.Controls.Runtime
{
    /// <summary>
    /// 控件在侧面板里配置的全部内容。会随设计器序列化进 . Designer.cs / XAML Tag。
    /// 字段名保持简短稳定，便于跨 .NET 版本序列化兼容。
    /// </summary>
    public sealed class NdbConfig
    {
        public string Endpoint { get; set; }
        public string Module { get; set; }

        /// <summary>鉴权方式：none | bearer | ot</summary>
        public string AuthMode { get; set; } = "none";
        public string BearerToken { get; set; }
        public string OtToken { get; set; }

        /// <summary>请求方法：GET | POST</summary>
        public string Method { get; set; } = "GET";
        public string BodyJson { get; set; } = "{}";
        public Dictionary<string, string> Query { get; set; } = new Dictionary<string, string>();

        /// <summary>返回 JSON 中取值的路径，例如 data.title 或 data.items[0].name</summary>
        public string ValuePath { get; set; } = "data.value";

        /// <summary>图片控件的取图路径，例如 /api/file/{id}/thumb</summary>
        public string ImagePath { get; set; }

        /// <summary>是否启用服务端实时图片流（SSE）</summary>
        public bool LiveStream { get; set; }

        /// <summary>失败时显示的占位文本</summary>
        public string FallbackText { get; set; } = "—";

        public NdbClient CreateClient()
        {
            var c = new NdbClient { Endpoint = Endpoint };
            if (AuthMode == "bearer") c.BearerToken = BearerToken;
            if (AuthMode == "ot") c.OtToken = OtToken;
            return c;
        }

        /// <summary>按 ValuePath 从响应 JSON 里取值。支持 data.items[0].name 形式。</summary>
        public static string ResolveValue(JObject root, string path)
        {
            if (root == null || string.IsNullOrWhiteSpace(path)) return root?.ToString(Formatting.Indented);
            JToken token = root;
            foreach (var seg in SplitPath(path))
            {
                if (token == null) return null;
                if (seg.Key != null)
                    token = token[seg.Key];
                else if (token is JArray arr)
                    token = seg.Index >= 0 && seg.Index < arr.Count ? arr[seg.Index] : null;
                else
                    return null;
            }
            if (token == null) return null;
            if (token.Type == JTokenType.String) return token.Value<string>();
            return token.ToString(Formatting.None);
        }

        private static List<Seg> SplitPath(string path)
        {
            var result = new List<Seg>();
            int i = 0;
            while (i < path.Length)
            {
                if (path[i] == '.') { i++; continue; }
                if (path[i] == '[')
                {
                    int j = path.IndexOf(']', i);
                    if (j < 0) break;
                    int idx;
                    if (int.TryParse(path.Substring(i + 1, j - i - 1), out idx)) result.Add(new Seg { Index = idx });
                    i = j + 1;
                    continue;
                }
                int k = i;
                while (k < path.Length && path[k] != '.' && path[k] != '[') k++;
                result.Add(new Seg { Key = path.Substring(i, k - i) });
                i = k;
            }
            return result;
        }

        private struct Seg { public string Key; public int Index; }
    }
}
