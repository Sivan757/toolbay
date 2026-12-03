(function (global) {
  var ctx = global.__TOOLBAY_CTX__ || {};
  var slug = ctx.slug || '';
  var apiBase = ctx.apiBase || ('/_data/' + encodeURIComponent(slug));
  var token = ctx.token || '';

  async function request(path, options) {
    var opts = options || {};
    var headers = Object.assign({}, opts.headers || {}, {
      'X-ToolBay-Token': token
    });
    if (opts.body !== undefined && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }
    var res = await fetch(apiBase + path, Object.assign({}, opts, { headers: headers }));
    if (!res.ok) {
      var errText = '';
      try {
        var errJson = await res.json();
        errText = errJson.error || errJson.message || res.statusText;
      } catch (_) {
        errText = res.statusText;
      }
      throw new Error('ToolBay SDK (' + res.status + '): ' + errText);
    }
    if (res.status === 204) return null;
    return res.json();
  }

  var ToolBay = {
    info: function () {
      return {
        slug: slug,
        version: ctx.version || 0,
        readOnly: Boolean(ctx.readOnly),
        apiBase: apiBase
      };
    },

    kv: {
      list: async function () {
        var res = await request('/kv');
        return res.items || [];
      },
      get: async function (key) {
        try {
          var res = await request('/kv/' + encodeURIComponent(key));
          return res.value;
        } catch (err) {
          if (String(err.message).indexOf('(404)') !== -1) {
            return null;
          }
          throw err;
        }
      },
      set: async function (key, value) {
        var res = await request('/kv/' + encodeURIComponent(key), {
          method: 'PUT',
          body: JSON.stringify({ value: value })
        });
        return res.value;
      },
      del: async function (key) {
        return request('/kv/' + encodeURIComponent(key), { method: 'DELETE' });
      }
    },

    table: function (tableName) {
      var encoded = encodeURIComponent(tableName);
      return {
        list: async function (limit) {
          var qs = limit ? ('?limit=' + encodeURIComponent(limit)) : '';
          var res = await request('/tables/' + encoded + qs);
          return res.items || [];
        },
        add: async function (data) {
          return request('/tables/' + encoded, {
            method: 'POST',
            body: JSON.stringify({ data: data })
          });
        },
        update: async function (id, patch) {
          return request('/tables/' + encoded + '/' + encodeURIComponent(id), {
            method: 'PATCH',
            body: JSON.stringify({ data: patch })
          });
        },
        remove: async function (id) {
          return request('/tables/' + encoded + '/' + encodeURIComponent(id), {
            method: 'DELETE'
          });
        },
        clear: async function () {
          return request('/tables/' + encoded, { method: 'DELETE' });
        },
        exportUrl: function (format) {
          var fmt = format === 'json' ? 'json' : 'csv';
          return apiBase + '/export/' + encoded + '?format=' + fmt + '&token=' + encodeURIComponent(token);
        }
      };
    }
  };

  global.ToolBay = ToolBay;
})(window);
