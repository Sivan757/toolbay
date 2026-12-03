package seed

import (
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/service"
)

// EnsureDemos seeds two self-contained Chinese micro-app demos on first boot when tb_tools is empty.
func EnsureDemos(svc *service.Service) error {
	count, err := svc.App().CountRecords(schema.ColTools)
	if err != nil || count > 0 {
		return err
	}

	official := &auth.Actor{
		ID:      "",
		Email:   "",
		Name:    "ToolBay 官方",
		Role:    "admin",
		IsAdmin: true,
	}

	strict := true
	allowCDN := false

	// 1. team-lunch v1
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "team-lunch",
		Name:             "团队午餐拼单助手",
		Description:      "免登录在线拼单，切换历史版本时已点菜品与店铺公告数据完整保留。",
		Category:         "团队协作",
		Changelog:        "v1：基础点单表单与实时拼单列表",
		Visibility:       "public",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        []byte(teamLunchV1HTML),
		Activate:         true,
	}, official); err != nil {
		return err
	}

	// 2. team-lunch v2 (active)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "team-lunch",
		Name:             "团队午餐拼单助手",
		Description:      "免登录在线拼单，切换历史版本时已点菜品与店铺公告数据完整保留。",
		Category:         "团队协作",
		Changelog:        "v2：新增预算统计、热门菜品排行、行内公告编辑与一键导出 CSV",
		Visibility:       "public",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        []byte(teamLunchV2HTML),
		Activate:         true,
	}, official); err != nil {
		return err
	}

	_, _ = svc.SetKV("team-lunch", "restaurant_note", map[string]any{
		"shop":     "潮汕黄牛肉火锅 · 拼单专场",
		"deadline": "11:45 截单",
		"notice":   "满 120 免配送费，请备注是否加香菜",
	}, "seed")

	sampleOrders := []map[string]any{
		{"member": "林晓宇", "dish": "吊龙牛肉粿条", "price": 34, "note": "少葱多肉", "status": "已付款"},
		{"member": "陈思远", "dish": "嫩肉牛肉炒饭", "price": 28, "note": "加煎蛋", "status": "已点"},
		{"member": "周若琳", "dish": "牛丸鲜肉汤粉", "price": 26, "note": "不要香菜", "status": "已付款"},
		{"member": "张明哲", "dish": "吊龙牛肉粿条", "price": 34, "note": "正常辣", "status": "已点"},
	}
	for _, row := range sampleOrders {
		_, _ = svc.AddRow("team-lunch", "orders", row, "seed")
	}

	// 3. quick-feedback v1 (active)
	if _, _, err := svc.Publish(service.PublishInput{
		Slug:             "quick-feedback",
		Name:             "团队需求与缺陷收集单",
		Description:      "单页轻量问题收集与状态流转看板，工单自动沉淀至在线表格。",
		Category:         "研发效能",
		Changelog:        "v1：支持快速提报、状态筛选与流转",
		Visibility:       "public",
		StrictCSP:        &strict,
		AllowExternalCDN: &allowCDN,
		SourceType:       "seed",
		HTMLBytes:        []byte(quickFeedbackHTML),
		Activate:         true,
	}, official); err != nil {
		return err
	}

	sampleIssues := []map[string]any{
		{"title": "内网知识库支持 PDF 批量拖拽上传", "reporter": "产品部-李敏", "priority": "高", "status": "进行中", "detail": "目前单次只能传一个文件"},
		{"title": "周报生成器增加 Markdown 导出按钮", "reporter": "研发部-王磊", "priority": "中", "status": "待处理", "detail": "方便同步到飞书文档"},
		{"title": "会议室大屏看板适配 1080P 竖屏", "reporter": "行政部-赵欣", "priority": "低", "status": "已完成", "detail": "已验证通过"},
	}
	for _, row := range sampleIssues {
		_, _ = svc.AddRow("quick-feedback", "issues", row, "seed")
	}

	return nil
}

const teamLunchV1HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>团队午餐拼单助手 (v1 基础版)</title>
  <style>
    * { box-sizing: border-box; }
    body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif; background: #F8F8F6; color: #141413; padding: 32px 20px; font-variant-numeric: tabular-nums; }
    .wrap { max-width: 780px; margin: 0 auto; }
    h1 { margin: 0; font-size: 24px; font-weight: 650; letter-spacing: -0.02em; }
    .sub { margin-top: 6px; color: #52524E; font-size: 14px; }
    .card { background: #FFFFFF; border: 1px solid #E5E5E0; border-radius: 14px; padding: 20px; margin-top: 18px; }
    .grid { display: grid; grid-template-columns: 1fr 1.2fr 96px 1fr auto; gap: 8px; margin-top: 12px; }
    input, button { padding: 9px 12px; border-radius: 8px; border: 1px solid #E5E5E0; font-size: 14px; font-family: inherit; }
    button { background: #141413; color: #fff; border: none; cursor: pointer; font-weight: 500; }
    table { width: 100%; border-collapse: collapse; margin-top: 12px; font-size: 14px; }
    th, td { text-align: left; padding: 10px 8px; border-bottom: 1px solid #F1F1EE; }
    th { color: #6E6E68; font-weight: 500; font-size: 13px; }
    .del { background: transparent; color: #BE123C; padding: 4px 8px; font-size: 13px; }
    @media (max-width: 680px) { .grid { grid-template-columns: 1fr; } }
  </style>
</head>
<body>
  <div class="wrap">
    <h1>团队午餐拼单助手</h1>
    <div id="note" class="sub">v1 基础版 · 正在读取店铺信息...</div>

    <div class="card">
      <div style="font-weight:600;font-size:15px;">新增点单</div>
      <form id="orderForm" class="grid">
        <input id="member" placeholder="姓名" required />
        <input id="dish" placeholder="菜品" required />
        <input id="price" type="number" min="1" step="0.5" placeholder="金额" required />
        <input id="noteInput" placeholder="备注（可选）" />
        <button type="submit">加入</button>
      </form>
    </div>

    <div class="card">
      <div style="display:flex;justify-content:space-between;align-items:center;">
        <span style="font-weight:600;font-size:15px;">已点清单</span>
        <span id="summary" style="color:#6E6E68;font-size:13px;"></span>
      </div>
      <table>
        <thead><tr><th>成员</th><th>菜品</th><th>金额</th><th>备注</th><th></th></tr></thead>
        <tbody id="rows"></tbody>
      </table>
    </div>
  </div>
  <script>
    const orders = ToolBay.table('orders');
    function esc(s) { return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
    async function load() {
      const note = await ToolBay.kv.get('restaurant_note');
      document.getElementById('note').textContent = note
        ? 'v1 基础版 · ' + (note.shop || '') + ' · ' + (note.deadline || '') + ' · ' + (note.notice || '')
        : 'v1 基础版 · 暂无店铺公告';
      const list = await orders.list();
      let total = 0;
      const tbody = document.getElementById('rows');
      tbody.innerHTML = '';
      for (const item of list) {
        const d = item.data || {};
        total += Number(d.price || 0);
        const tr = document.createElement('tr');
        tr.innerHTML = '<td>' + esc(d.member) + '</td><td>' + esc(d.dish) + '</td><td>¥' + Number(d.price || 0).toFixed(1) + '</td><td style="color:#6E6E68">' + esc(d.note || '-') + '</td><td style="text-align:right"><button class="del">移除</button></td>';
        tr.querySelector('button').onclick = async () => { await orders.remove(item.id); load(); };
        tbody.appendChild(tr);
      }
      document.getElementById('summary').textContent = list.length + ' 份 · 合计 ¥' + total.toFixed(1);
    }
    document.getElementById('orderForm').onsubmit = async (e) => {
      e.preventDefault();
      await orders.add({
        member: document.getElementById('member').value.trim(),
        dish: document.getElementById('dish').value.trim(),
        price: Number(document.getElementById('price').value),
        note: document.getElementById('noteInput').value.trim(),
        status: '已点'
      });
      e.target.reset();
      load();
    };
    load();
  </script>
</body>
</html>`

const teamLunchV2HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>团队午餐拼单助手 (v2 增强版)</title>
  <style>
    :root { --bg: #F8F8F6; --card: #FFFFFF; --subtle: #F1F1EE; --ink: #141413; --sec: #52524E; --muted: #6E6E68; --line: #E5E5E0; --accent: #2347E5; --ok: #0F766E; }
    * { box-sizing: border-box; }
    body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif; background: var(--bg); color: var(--ink); padding: 32px 20px; font-variant-numeric: tabular-nums; }
    .wrap { max-width: 980px; margin: 0 auto; }
    .header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-end; gap: 16px; border-bottom: 1px solid var(--line); padding-bottom: 18px; }
    h1 { margin: 0; font-size: 26px; font-weight: 650; letter-spacing: -0.025em; }
    .sub { margin-top: 6px; font-size: 14px; color: var(--sec); display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
    .actions { display: flex; gap: 8px; }
    button { font-family: inherit; font-size: 13px; font-weight: 500; border-radius: 8px; padding: 7px 13px; cursor: pointer; border: 1px solid var(--line); background: var(--card); color: var(--ink); }
    button.primary { background: var(--ink); color: #fff; border-color: var(--ink); }
    button:hover { background: var(--subtle); }
    button.primary:hover { opacity: 0.9; background: var(--ink); }
    .note-editor { margin-top: 14px; display: none; grid-template-columns: 1.2fr 1fr 1.6fr auto; gap: 8px; background: var(--card); border: 1px solid var(--line); border-radius: 12px; padding: 12px; }
    .note-editor.open { display: grid; }
    .metrics { display: grid; grid-template-columns: repeat(3, 1fr); gap: 1px; background: var(--line); border: 1px solid var(--line); border-radius: 14px; overflow: hidden; margin-top: 20px; }
    .metric { background: var(--card); padding: 16px 20px; }
    .metric-label { font-size: 13px; color: var(--muted); }
    .metric-val { font-size: 26px; font-weight: 650; letter-spacing: -0.02em; margin-top: 4px; }
    .card { background: var(--card); border: 1px solid var(--line); border-radius: 14px; padding: 18px 20px; margin-top: 16px; }
    .form-grid { display: grid; grid-template-columns: 1fr 1.3fr 96px 1.2fr auto; gap: 8px; margin-top: 12px; }
    input { padding: 8px 11px; border-radius: 8px; border: 1px solid var(--line); font-size: 14px; font-family: inherit; background: var(--bg); color: var(--ink); }
    input:focus { outline: none; border-color: var(--accent); background: #fff; }
    .layout { display: grid; grid-template-columns: 1.75fr 1fr; gap: 16px; margin-top: 16px; }
    table { width: 100%; border-collapse: collapse; margin-top: 10px; font-size: 14px; }
    th, td { text-align: left; padding: 11px 8px; border-bottom: 1px solid var(--subtle); }
    th { font-size: 13px; color: var(--muted); font-weight: 500; }
    .status-btn { border: none; padding: 3px 10px; font-size: 13px; border-radius: 6px; }
    .status-btn.paid { background: #ECFDF5; color: var(--ok); }
    .status-btn.unpaid { background: var(--subtle); color: var(--sec); }
    .del-btn { border: none; background: transparent; color: var(--muted); padding: 3px 6px; }
    .del-btn:hover { color: #BE123C; background: transparent; }
    .bar-row { margin-top: 14px; }
    .bar-head { display: flex; justify-content: space-between; font-size: 13px; margin-bottom: 5px; }
    .bar-track { height: 6px; background: var(--subtle); border-radius: 999px; overflow: hidden; }
    .bar-fill { height: 100%; background: var(--accent); border-radius: 999px; }
    @media (max-width: 820px) { .layout, .form-grid, .metrics, .note-editor { grid-template-columns: 1fr; } }
  </style>
</head>
<body>
  <div class="wrap">
    <div class="header">
      <div>
        <h1>团队午餐拼单助手</h1>
        <div class="sub">
          <span id="noteText">正在加载店铺公告...</span>
          <button id="toggleNoteBtn" type="button" style="padding:3px 9px;">修改公告</button>
        </div>
      </div>
      <div class="actions">
        <button id="refreshBtn" type="button">刷新</button>
        <button id="exportBtn" type="button">导出 CSV</button>
      </div>
    </div>

    <form id="noteEditor" class="note-editor">
      <input id="shopInput" placeholder="店铺名称" required />
      <input id="deadlineInput" placeholder="截单时间" />
      <input id="noticeInput" placeholder="拼单说明" />
      <button type="submit" class="primary">保存公告</button>
    </form>

    <div class="metrics">
      <div class="metric"><div class="metric-label">参与份数</div><div class="metric-val" id="statCount">-</div></div>
      <div class="metric"><div class="metric-label">拼单总额</div><div class="metric-val" id="statSum">-</div></div>
      <div class="metric"><div class="metric-label">已付款进度</div><div class="metric-val" id="statPaid">-</div></div>
    </div>

    <div class="card">
      <div style="font-size:15px;font-weight:600;">新增点单</div>
      <form id="orderForm" class="form-grid">
        <input id="member" placeholder="成员姓名" required />
        <input id="dish" placeholder="菜品名称" required />
        <input id="price" type="number" min="1" step="0.5" placeholder="金额" required />
        <input id="noteInput" placeholder="备注（如：不要香菜）" />
        <button type="submit" class="primary">加入拼单</button>
      </form>
    </div>

    <div class="layout">
      <div class="card" style="margin-top:0;">
        <div style="font-size:15px;font-weight:600;">实时点单明细</div>
        <table>
          <thead><tr><th>成员</th><th>菜品</th><th>金额</th><th>备注</th><th>状态</th><th></th></tr></thead>
          <tbody id="rows"></tbody>
        </table>
      </div>
      <div class="card" style="margin-top:0;">
        <div style="font-size:15px;font-weight:600;">热门菜品排行</div>
        <div id="chart"></div>
      </div>
    </div>
  </div>
  <script>
    const orders = ToolBay.table('orders');
    let currentNote = {};

    function esc(s) {
      return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
    }

    async function render() {
      currentNote = (await ToolBay.kv.get('restaurant_note')) || {};
      document.getElementById('noteText').textContent =
        'v2 增强版 · ' + (currentNote.shop || '今日拼单') + ' · ' + (currentNote.deadline || '11:45 截单') + ' · ' + (currentNote.notice || '欢迎加入拼单');
      document.getElementById('shopInput').value = currentNote.shop || '';
      document.getElementById('deadlineInput').value = currentNote.deadline || '';
      document.getElementById('noticeInput').value = currentNote.notice || '';

      const list = await orders.list();
      let sum = 0, paidCount = 0;
      const dishCounts = {};
      const tbody = document.getElementById('rows');
      tbody.innerHTML = '';

      for (const item of list) {
        const d = item.data || {};
        const price = Number(d.price || 0);
        sum += price;
        if (d.status === '已付款') paidCount++;
        const dishName = d.dish || '未命名';
        dishCounts[dishName] = (dishCounts[dishName] || 0) + 1;

        const tr = document.createElement('tr');
        const isPaid = d.status === '已付款';
        tr.innerHTML =
          '<td style="font-weight:500;">' + esc(d.member) + '</td>' +
          '<td>' + esc(dishName) + '</td>' +
          '<td>¥' + price.toFixed(1) + '</td>' +
          '<td style="color:var(--muted);">' + esc(d.note || '-') + '</td>' +
          '<td><button type="button" class="status-btn ' + (isPaid ? 'paid' : 'unpaid') + '">' + esc(d.status || '已点') + '</button></td>' +
          '<td style="text-align:right;"><button type="button" class="del-btn">撤回</button></td>';
        tr.children[4].querySelector('button').onclick = async () => {
          await orders.update(item.id, { status: isPaid ? '已点' : '已付款' });
          render();
        };
        tr.children[5].querySelector('button').onclick = async () => {
          await orders.remove(item.id);
          render();
        };
        tbody.appendChild(tr);
      }

      document.getElementById('statCount').textContent = list.length + ' 份';
      document.getElementById('statSum').textContent = '¥' + sum.toFixed(1);
      document.getElementById('statPaid').textContent = paidCount + ' / ' + list.length;

      const entries = Object.entries(dishCounts).sort((a, b) => b[1] - a[1]);
      const maxVal = entries.length ? entries[0][1] : 1;
      const chart = document.getElementById('chart');
      chart.innerHTML = entries.length ? '' : '<div style="color:var(--muted);font-size:13px;margin-top:12px;">暂无菜品数据</div>';
      for (const [dish, cnt] of entries) {
        const pct = Math.round((cnt / maxVal) * 100);
        const div = document.createElement('div');
        div.className = 'bar-row';
        div.innerHTML = '<div class="bar-head"><span>' + esc(dish) + '</span><span style="color:var(--muted)">' + cnt + ' 份</span></div>' +
          '<div class="bar-track"><div class="bar-fill" style="width:' + pct + '%"></div></div>';
        chart.appendChild(div);
      }
    }

    document.getElementById('toggleNoteBtn').onclick = () => {
      document.getElementById('noteEditor').classList.toggle('open');
    };
    document.getElementById('noteEditor').onsubmit = async (e) => {
      e.preventDefault();
      await ToolBay.kv.set('restaurant_note', {
        shop: document.getElementById('shopInput').value.trim(),
        deadline: document.getElementById('deadlineInput').value.trim(),
        notice: document.getElementById('noticeInput').value.trim()
      });
      document.getElementById('noteEditor').classList.remove('open');
      render();
    };
    document.getElementById('orderForm').onsubmit = async (e) => {
      e.preventDefault();
      await orders.add({
        member: document.getElementById('member').value.trim(),
        dish: document.getElementById('dish').value.trim(),
        price: Number(document.getElementById('price').value),
        note: document.getElementById('noteInput').value.trim(),
        status: '已点'
      });
      e.target.reset();
      render();
    };
    document.getElementById('refreshBtn').onclick = render;
    document.getElementById('exportBtn').onclick = () => { window.open(orders.exportUrl('csv'), '_blank'); };
    render();
  </script>
</body>
</html>`

const quickFeedbackHTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>团队需求与缺陷收集单</title>
  <style>
    :root { --bg: #F8F8F6; --card: #FFFFFF; --subtle: #F1F1EE; --ink: #141413; --sec: #52524E; --muted: #6E6E68; --line: #E5E5E0; --accent: #2347E5; }
    * { box-sizing: border-box; }
    body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif; background: var(--bg); color: var(--ink); padding: 32px 20px; font-variant-numeric: tabular-nums; }
    .wrap { max-width: 840px; margin: 0 auto; }
    h1 { margin: 0; font-size: 24px; font-weight: 650; letter-spacing: -0.02em; }
    .sub { margin-top: 6px; color: var(--sec); font-size: 14px; }
    .card { background: var(--card); border: 1px solid var(--line); border-radius: 14px; padding: 18px 20px; margin-top: 16px; }
    .form { display: grid; grid-template-columns: 1.6fr 1fr 110px; gap: 10px; margin-top: 12px; }
    input, select, textarea { padding: 9px 12px; border: 1px solid var(--line); border-radius: 8px; font-size: 14px; font-family: inherit; background: var(--bg); color: var(--ink); }
    input:focus, textarea:focus, select:focus { outline: none; border-color: var(--accent); background: #fff; }
    textarea { grid-column: 1 / -1; resize: vertical; min-height: 68px; }
    button { font-family: inherit; font-size: 13px; font-weight: 500; border-radius: 8px; padding: 8px 14px; border: none; cursor: pointer; }
    .primary { background: var(--ink); color: #fff; }
    .seg { display: inline-flex; background: var(--subtle); padding: 3px; border-radius: 10px; margin-bottom: 12px; }
    .seg-btn { background: transparent; color: var(--sec); padding: 5px 12px; border-radius: 7px; }
    .seg-btn.active { background: var(--card); color: var(--ink); box-shadow: 0 1px 2px rgba(0,0,0,0.06); }
    .row { border-top: 1px solid var(--subtle); padding: 14px 0; display: flex; justify-content: space-between; gap: 14px; align-items: flex-start; }
    .row:first-child { border-top: none; padding-top: 4px; }
    .meta { font-size: 13px; color: var(--muted); margin-top: 4px; }
    .act { background: var(--subtle); color: var(--ink); padding: 5px 10px; }
    .del { background: transparent; color: #BE123C; padding: 5px 8px; }
    @media (max-width: 640px) { .form { grid-template-columns: 1fr; } .row { flex-direction: column; } }
  </style>
</head>
<body>
  <div class="wrap">
    <h1>团队需求与缺陷收集单</h1>
    <div class="sub">所有提报自动同步至 ToolBay 在线表 issues</div>

    <div class="card">
      <div style="font-size:15px;font-weight:600;">提报新问题或建议</div>
      <form id="f" class="form">
        <input id="title" placeholder="需求或问题标题" required />
        <input id="reporter" placeholder="提报人（如：研发-张三）" required />
        <select id="priority"><option value="高">高优</option><option value="中" selected>中优</option><option value="低">低优</option></select>
        <textarea id="detail" placeholder="补充背景说明或复现步骤..."></textarea>
        <button type="submit" class="primary" style="grid-column:1/-1;">提交工单</button>
      </form>
    </div>

    <div class="card">
      <div class="seg" id="filters">
        <button type="button" class="seg-btn active" data-s="全部">全部</button>
        <button type="button" class="seg-btn" data-s="待处理">待处理</button>
        <button type="button" class="seg-btn" data-s="进行中">进行中</button>
        <button type="button" class="seg-btn" data-s="已完成">已完成</button>
      </div>
      <div id="list"></div>
    </div>
  </div>
  <script>
    const issues = ToolBay.table('issues');
    let filterStatus = '全部';
    const nextStatus = { '待处理': '进行中', '进行中': '已完成', '已完成': '待处理' };
    function esc(s) { return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
    async function render() {
      const rows = await issues.list();
      const box = document.getElementById('list');
      const filtered = rows.filter(r => filterStatus === '全部' || (r.data && r.data.status === filterStatus));
      box.innerHTML = filtered.length ? '' : '<div style="color:var(--muted);font-size:14px;padding:12px 0;">当前筛选下暂无工单</div>';
      for (const r of filtered) {
        const d = r.data || {};
        const el = document.createElement('div');
        el.className = 'row';
        el.innerHTML =
          '<div><div style="font-size:15px;font-weight:550;">' + esc(d.title) + '</div>' +
          '<div class="meta">' + esc(d.status || '待处理') + ' · 优先级 ' + esc(d.priority || '中') + ' · ' + esc(d.reporter) + (d.detail ? ' · ' + esc(d.detail) : '') + '</div></div>' +
          '<div style="display:flex;gap:6px;flex-shrink:0;"><button type="button" class="act" data-act="next">流转状态</button><button type="button" class="del" data-act="del">删除</button></div>';
        el.querySelector('[data-act="next"]').onclick = async () => {
          await issues.update(r.id, { status: nextStatus[d.status] || '进行中' });
          render();
        };
        el.querySelector('[data-act="del"]').onclick = async () => {
          await issues.remove(r.id);
          render();
        };
        box.appendChild(el);
      }
    }
    document.getElementById('filters').onclick = (e) => {
      if (!e.target.dataset.s) return;
      filterStatus = e.target.dataset.s;
      document.querySelectorAll('#filters .seg-btn').forEach(b => b.classList.toggle('active', b.dataset.s === filterStatus));
      render();
    };
    document.getElementById('f').onsubmit = async (e) => {
      e.preventDefault();
      await issues.add({
        title: document.getElementById('title').value.trim(),
        reporter: document.getElementById('reporter').value.trim(),
        priority: document.getElementById('priority').value,
        detail: document.getElementById('detail').value.trim(),
        status: '待处理'
      });
      e.target.reset();
      render();
    };
    render();
  </script>
</body>
</html>`
