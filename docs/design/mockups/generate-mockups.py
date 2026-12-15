import json, os
OUT=os.path.join(os.path.dirname(os.path.abspath(__file__)), '')  # writes next to this script (the mockups folder)
T='#e9edf2'; M='#a3adba'; BG='#0f1216'; SIDE='#151a20'; CARD='#1a2027'; BD='#2b333d'; AC='#5cb3ff'; OK='#4ade80'; WARN='#ffb454'

def head(title):
    return f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{title}</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&amp;display=swap">
<style>
body{{margin:0;background:{BG}}}
a{{color:{AC}}}a:hover{{color:#9bd0ff}}
</style>
</helmet>
'''
def foot():
    return '''</x-dc>
<script type="text/x-dc" data-dc-script data-props='{}'>
class Component extends DCLogic {
renderVals() {
return {};
}
}
</script>
</body>
</html>
'''
F="font-family:Inter,system-ui,sans-serif;"
def nav(label, sub, dot, active=False):
    bg = f'background:{CARD};border:1px solid {BD};' if active else 'border:1px solid transparent;'
    wt = '600' if active else '500'
    d = f'<span aria-hidden="true" style="width:10px;height:10px;border-radius:50%;background:{dot};flex:none"></span>' if dot else '<span aria-hidden="true" style="width:10px;height:10px;flex:none"></span>'
    s = f'<span style="font-size:12px;color:{M}">{sub}</span>' if sub else ''
    return f'''<a href="#" style="display:flex;align-items:center;gap:12px;min-height:44px;padding:4px 12px;border-radius:10px;text-decoration:none;color:{T};{bg}">{d}<span style="display:flex;flex-direction:column;line-height:1.25"><span style="font-size:15px;font-weight:{wt}">{label}</span>{s}</span></a>
'''
def sidebar(active):
    return f'''<nav aria-label="SimpleVoice sections" style="flex:0 0 260px;box-sizing:border-box;background:{SIDE};border-right:1px solid {BD};padding:20px 14px;display:flex;flex-direction:column;gap:6px;{F}color:{T}">
<div style="padding:4px 12px 16px"><div style="font-size:20px;font-weight:700">SimpleVoice OBS</div><div style="font-size:12px;color:{M};margin-top:2px">Version 1.1.0</div></div>
{nav("Settings","Engine, voices, pairing",None,active=="settings")}
<div style="font-size:12px;font-weight:600;letter-spacing:.06em;color:{M};padding:16px 12px 4px;text-transform:uppercase">Platforms and alerts</div>
{nav("Rumble","Connected","#85c742",active=="rumble")}
{nav("YouTube","Not connected","#6b7380",active=="youtube")}
{nav("Twitch","Connected as eikira","#9146ff",active=="twitch")}
{nav("Kick","Not connected","#6b7380",active=="kick")}
<div style="font-size:12px;font-weight:600;letter-spacing:.06em;color:{M};padding:16px 12px 4px;text-transform:uppercase">More</div>
{nav("Placeholder","Rarely used tools",None,active=="more")}
<div style="flex:1"></div>
<div style="padding:12px;border:1px solid {BD};border-radius:10px;font-size:12px;color:{M};line-height:1.5"><span style="color:{OK}">Extension 0.3.5 connected.</span><br>Listening on this computer only.</div>
</nav>
'''
def btn(label, primary=False, w=''):
    if primary:
        return f'<button style="min-height:44px;padding:0 18px;border-radius:10px;border:0;background:{AC};color:#08121c;font:600 14px Inter,system-ui,sans-serif;{w}">{label}</button>'
    return f'<button style="min-height:44px;padding:0 16px;border-radius:10px;border:1px solid {BD};background:transparent;color:{T};font:500 14px Inter,system-ui,sans-serif;{w}">{label}</button>'
def card(title, body, extra=''):
    return f'''<section style="background:{CARD};border:1px solid {BD};border-radius:14px;padding:20px;display:flex;flex-direction:column;gap:14px;box-sizing:border-box;{extra}">
<h2 style="margin:0;font-size:17px;font-weight:600">{title}</h2>
{body}
</section>
'''
def field(label, value, fid, w='100%'):
    return f'''<div style="display:flex;flex-direction:column;gap:6px"><label for="{fid}" style="font-size:13px;color:{M}">{label}</label><input id="{fid}" value="{value}" style="box-sizing:border-box;width:{w};min-height:44px;padding:0 12px;border-radius:10px;border:1px solid {BD};background:{BG};color:{T};font:400 14px Inter,system-ui,sans-serif"></div>'''
def select(label, value, fid):
    return f'''<div style="display:flex;flex-direction:column;gap:6px"><label for="{fid}" style="font-size:13px;color:{M}">{label}</label><select id="{fid}" style="box-sizing:border-box;width:100%;min-height:44px;padding:0 12px;border-radius:10px;border:1px solid {BD};background:{BG};color:{T};font:400 14px Inter,system-ui,sans-serif"><option>{value}</option></select></div>'''
def toggle(on, label):
    bg = AC if on else '#3a4350'; pos = 'right:3px' if on else 'left:3px'
    txt = 'On' if on else 'Off'
    return f'''<span style="display:inline-flex;align-items:center;gap:10px;font-size:14px;color:{T}"><span aria-hidden="true" style="position:relative;display:inline-block;width:44px;height:26px;border-radius:13px;background:{bg}"><span style="position:absolute;top:3px;{pos};width:20px;height:20px;border-radius:50%;background:#fff"></span></span><span>{label}: {txt}</span></span>'''
def page_open(active, title, sub, actions=''):
    return f'''<div style="display:flex;flex-wrap:wrap;min-height:100%;background:{BG};{F}color:{T}">
{sidebar(active)}<main style="flex:999 1 560px;min-width:0;padding:28px 32px;display:flex;flex-direction:column;gap:20px;box-sizing:border-box">
<header style="display:flex;flex-wrap:wrap;align-items:center;gap:16px;justify-content:space-between"><div><h1 style="margin:0;font-size:28px;font-weight:700">{title}</h1><p style="margin:4px 0 0;font-size:14px;color:{M}">{sub}</p></div><div style="display:flex;gap:10px;flex-wrap:wrap">{actions}</div></header>
'''
PAGE_CLOSE='</main>\n</div>\n'

# ---------- 1. Settings ----------
pair = f'''<p style="margin:0;font-size:14px;color:{M};line-height:1.5">Paste the pairing code into the extension once. Every call is signed, so the secret itself never travels over the network.</p>
{field("Pairing code","sv1.127.0.0.1:8787.k3Q9…x7A","f1")}
<div style="display:flex;gap:10px;flex-wrap:wrap">{btn("Copy code",True)}{btn("Show secret")}{btn("Make a new secret")}</div>
<p style="margin:0;font-size:13px;color:{M}">Listening on this computer only. Extension 0.3.5 is connected.</p>'''
eng = f'''{select("Engine","Automatic (MLX on this Mac, else the regular engine)","f2")}
<div style="display:flex;align-items:center;gap:10px;font-size:14px"><span aria-hidden="true" style="width:10px;height:10px;border-radius:50%;background:{OK}"></span><span>Ready: MLX (Apple GPU), model loaded</span></div>
<div style="display:flex;gap:10px;flex-wrap:wrap">{btn("Restart engine")}{btn("Engine log")}</div>'''
def voice(n, d):
    return f'''<div style="display:flex;align-items:center;justify-content:space-between;gap:10px;min-height:48px;border-top:1px solid {BD}"><div><div style="font-size:15px;font-weight:500">{n}</div><div style="font-size:12px;color:{M}">{d}</div></div>{btn("Test")}</div>'''
voices = f'''<div style="display:flex;flex-direction:column">{voice("narrator","Command !voice · cloned from narrator.wav")}{voice("robot","Command !robot · cloned from robot.wav")}{voice("granny","Command !granny · cloned from granny.wav")}</div>
<div>{btn("Add a voice")}</div>'''
def sb(n, c):
    return f'''<div style="display:flex;align-items:center;justify-content:space-between;gap:10px;min-height:48px;border-top:1px solid {BD}"><div><div style="font-size:15px;font-weight:500">:{n}:</div><div style="font-size:12px;color:{M}">{c}</div></div><div style="display:flex;gap:8px">{btn("Play test")}{btn("Rename")}</div></div>'''
sbs = f'''<div style="display:flex;flex-direction:column">{sb("airhorn","1.2 s · volume 80%")}{sb("clap","0.8 s · volume 100%")}{sb("bruh","0.6 s · volume 90%")}</div>
<div>{btn("Add a soundbite")}</div>'''
test = f'''<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:flex-end"><div style="flex:1 1 320px">{field("Text to speak","Hello chat, this is a test.","f3")}</div><div style="flex:0 0 200px">{select("Voice","narrator","f4")}</div>{btn("Speak",True)}</div>'''
main = head("SimpleVoice Settings") + page_open("settings","Settings","Engine, voices, soundbites and pairing: what SimpleVoice had on one long page.") + f'''<div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:20px">
{card("Pairing with the extension",pair)}
{card("Engine",eng)}
{card("Voices",voices)}
{card("Soundbites (beta)",sbs)}
</div>
{card("Test",test)}
''' + PAGE_CLOSE + foot()
open(OUT+'Main.dc.html','w').write(main)

# ---------- 2. Platform page: Twitch alerts ----------
def row(ev, style, rule, on, tag=''):
    return f'''<div style="display:flex;flex-wrap:wrap;align-items:center;gap:14px;padding:14px 0;border-top:1px solid {BD}">
<div style="flex:1 1 200px"><div style="font-size:15px;font-weight:600">{ev}</div><div style="font-size:12px;color:{M}">{rule}</div></div>
<div style="flex:1 1 200px;font-size:14px;color:{T}">Style: <strong style="font-weight:600">{style}</strong></div>
<div style="flex:0 0 120px">{toggle(on,"Alert")}</div>
<div style="display:flex;gap:8px">{btn("Edit style")}{btn("Test")}</div>
</div>'''
tabs = f'''<div role="tablist" style="display:flex;gap:6px;border-bottom:1px solid {BD}">
<span role="tab" style="padding:12px 16px;font-size:15px;color:{M}">Connection</span>
<span role="tab" aria-selected="true" style="padding:12px 16px;font-size:15px;font-weight:600;border-bottom:2px solid {AC};color:{T}">Alerts</span>
<span role="tab" style="padding:12px 16px;font-size:15px;color:{M}">Chat and commands</span>
<span role="tab" style="padding:12px 16px;font-size:15px;color:{M}">Queue</span></div>'''
rows = (row("New follower","Follower pop-up","Every new follower",True)
 + row("Subscription","Sub banner","Tier 1, 2, 3 and Prime",True)
 + row("Resub message","Sub banner","With the viewer's message",True)
 + row("Gifted subscriptions","Gift burst","Shows the number of gifts",True)
 + row("Cheer (bits)","Bits clip (big)","1000 bits or more; below that: Bits small",True)
 + row("Cheer (bits)","Bits small","1 to 999 bits",True)
 + row("Raid","Raid banner","From 10 viewers",False))
url = f'''<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:flex-end"><div style="flex:1 1 360px">{field("OBS browser source address for Twitch alerts","http://127.0.0.1:8787/alerts/twitch/a8f3","f5")}</div>{btn("Copy address",True)}</div>
<p style="margin:0;font-size:13px;color:{M}">Add it in OBS as a Browser source, 1920 x 1080. The page is read-only: it can only show alerts.</p>'''
conn = f'''<div style="display:flex;flex-wrap:wrap;align-items:center;gap:12px"><span style="display:inline-flex;align-items:center;gap:8px;padding:8px 12px;border-radius:20px;border:1px solid {BD};font-size:14px"><span aria-hidden="true" style="width:10px;height:10px;border-radius:50%;background:{OK}"></span>Connected as eikira. Events arrive live.</span>{btn("Disconnect")}</div>'''
plat = head("Twitch alerts") + page_open("twitch","Twitch","One style per event type, separate from YouTube, Kick and Rumble.", btn("Test all alerts") + btn("New event style",True)) + tabs + f'''
{card("Connection",conn)}
{card("Events",rows)}
{card("OBS page",url)}
''' + PAGE_CLOSE + foot()
open(OUT+'Twitch.dc.html','w').write(plat)

# ---------- 3. Alert editor ----------
def layer(name, kind, sel):
    bg = f'background:{BG};border:1px solid {AC};' if sel else f'border:1px solid {BD};'
    return f'<div style="display:flex;justify-content:space-between;align-items:center;min-height:44px;padding:0 12px;border-radius:10px;{bg}font-size:14px"><span style="font-weight:{600 if sel else 500}">{name}</span><span style="font-size:12px;color:{M}">{kind}</span></div>'
layers = layer("Cheer clip","Video, WebM",False)+layer("Headline","Text",True)+layer("Viewer message","Text",False)+layer("Sound","Audio, Opus",False)
stage = f'''<div style="position:relative;width:100%;aspect-ratio:16/9;border-radius:12px;border:1px solid {BD};overflow:hidden;background:repeating-conic-gradient(#222831 0% 25%,#1a1f26 0% 50%) 0 0/24px 24px">
<div style="position:absolute;left:28%;top:6%;width:44%;height:56%;border:2px dashed {M};border-radius:8px;display:flex;align-items:center;justify-content:center;font-size:13px;color:{M};background:rgba(15,18,22,.55);text-align:center;padding:8px;box-sizing:border-box">cheer-big.webm<br>transparent video</div>
<div style="position:absolute;left:18%;top:68%;width:64%;box-sizing:border-box;padding:12px 18px;border-radius:12px;border:4px solid transparent;background:linear-gradient(#10141a,#10141a) padding-box,linear-gradient(90deg,#9146ff,#5cb3ff,#4ade80) border-box;text-align:center;font-size:22px;font-weight:700;color:#fff;outline:2px solid {AC};outline-offset:3px">Sam cheered 1500 bits!</div>
<div style="position:absolute;left:24%;top:88%;width:52%;text-align:center;font-size:13px;color:#fff;text-shadow:0 1px 3px #000">"Great stream, keep it up"</div>
<div style="position:absolute;left:8px;top:8px;padding:4px 8px;border-radius:6px;background:rgba(0,0,0,.6);font-size:11px;color:{M}">1920 x 1080 · layout shown at 40%</div>
</div>'''
def prop_group(title, body):
    return f'''<section style="border-top:1px solid {BD};padding-top:14px;display:flex;flex-direction:column;gap:10px"><h3 style="margin:0;font-size:14px;font-weight:600">{title}</h3>{body}</section>'''
def two(a,b): return f'<div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px">{a}{b}</div>'
props = f'''<div style="display:flex;flex-direction:column;gap:16px">
{prop_group("Text", field("Content","{name} cheered {amount} bits!","p1") + two(select("Font","Inter (installed)","p2"), field("Size","48 px","p3")) + two(field("Text colour","#ffffff","p4"), field("Outline","2 px · #5cb3ff","p5")))}
{prop_group("Box and border", two(field("Background box","#10141a · 90%","p6"), field("Corner radius","12 px","p7")) + select("Border","Multicolour, animated (purple, blue, green)","p8"))}
{prop_group("Position and size", two(field("X","18 %","p9"), field("Y","68 %","p10")) + two(field("Width","64 %","p11"), field("Layer order","Front","p12")))}
{prop_group("Animation", two(select("Enter","Slide in from the left + fade","p13"), select("Leave","Fade out","p14")) + two(field("Show for","6 s","p15"), select("Text effect","Typewriter","p16")))}
{prop_group("Plays when", two(select("Event","Cheer (bits)","p17"), field("Amount","1000 and more","p18")))}
</div>'''
edhead = f'<div style="font-size:14px;color:{M}"><a href="Twitch.dc.html">Twitch</a> › Alerts › Bits clip (big)</div>'
editor = head("Alert style editor") + f'''<div style="display:flex;flex-wrap:wrap;min-height:100%;background:{BG};{F}color:{T}">
{sidebar("twitch")}<main style="flex:999 1 560px;min-width:0;padding:28px 32px;display:flex;flex-direction:column;gap:20px;box-sizing:border-box">
{edhead}
<header style="display:flex;flex-wrap:wrap;align-items:center;gap:16px;justify-content:space-between"><h1 style="margin:0;font-size:28px;font-weight:700">Bits clip (big)</h1><div style="display:flex;gap:10px;flex-wrap:wrap">{btn("Test alert")}{btn("Discard")}{btn("Save style",True)}</div></header>
<div style="display:flex;flex-wrap:wrap;gap:20px;align-items:flex-start">
<div style="flex:1 1 520px;min-width:0;display:flex;flex-direction:column;gap:16px">
{stage}
<div style="display:flex;flex-wrap:wrap;gap:10px">{btn("Add media (video, GIF, WebP, PNG)")}{btn("Add text")}{btn("Add sound")}</div>
<section style="background:{CARD};border:1px solid {BD};border-radius:14px;padding:16px;display:flex;flex-direction:column;gap:8px"><h2 style="margin:0 0 4px;font-size:15px;font-weight:600">Layers</h2>{layers}</section>
</div>
<section style="flex:0 1 380px;min-width:300px;background:{CARD};border:1px solid {BD};border-radius:14px;padding:20px;box-sizing:border-box"><h2 style="margin:0 0 12px;font-size:17px;font-weight:600">Headline</h2>{props}</section>
</div>
</main>
</div>
''' + foot()
open(OUT+'AlertEditor.dc.html','w').write(editor)

boards = {
 "Main.dc.html":{"x":0,"y":0,"w":1360,"h":1180,"expand":"fill","title":"1. Settings (what SimpleVoice has today, in the new frame)"},
 "Twitch.dc.html":{"x":1440,"y":0,"w":1360,"h":1180,"expand":"fill","title":"2. A platform page: Twitch alerts"},
 "AlertEditor.dc.html":{"x":2880,"y":0,"w":1360,"h":1500,"expand":"fill","title":"3. Alert style editor: one event style"},
}
canvas={"v":3,"createdOnFiles":{"v":1,"at":"2026-12-05T07:20:00Z"},"title":"SimpleVoice OBS: new layout mockups","launch":{"view":"canvas"},"pages":[],"boards":boards,"order":list(boards.keys()),
"notes":{
 "t1":{"x":0,"y":-260,"text":"SimpleVoice OBS: new layout (mockup only, nothing works yet)","kind":"title1","maxW":4240},
 "n1":{"x":0,"y":-110,"w":380,"text":"Left menu replaces one long page. Settings keeps what exists today. Placeholder holds rarely used tools (Network, Info, logs).","fill":"blue"},
 "n2":{"x":1440,"y":-110,"w":380,"text":"Every platform has its own page and its own event styles. Rumble, YouTube and Kick get the same layout.","fill":"green"},
 "n3":{"x":2880,"y":-110,"w":380,"text":"Editor: drag clip and text on a 16:9 stage, style text, border and animation. Fonts are the ones installed on the OBS PC.","fill":"orange"}
}, "designSystems":[]}
open(OUT+'canvas.json','w').write(json.dumps(canvas,indent=1))
print('ok')
