# Corre en el servidor por SSH, sin dejar nada instalado. Solo lee. Recibe A (dict) y contesta un JSON.
import ast, glob, hashlib, json, os, re, subprocess, sys

SECRETO = re.compile(r'''((?:pass(?:word|wd)?|clave|token|secret|api_?key|private_key)\w*["']?\s*(?:[=:,]|\)\s*or)\s*["'])[^"'\s]{6,}(["'])''', re.I)
SUELTO = re.compile(r'\b(cfat_|cfut_|sk-|ghp_|github_pat_|xox[bp]-|AKIA|AIza|EAA)[A-Za-z0-9_\-]{12,}')
tapa = lambda s: SUELTO.sub(r'\1…', SECRETO.sub(r'\1…\2', s))
BASURA = ('.git', '__pycache__', 'node_modules', 'lib', 'tests')


def corre(cmd, entrada=None, t=25):
    p = subprocess.run(cmd, input=entrada, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=t, universal_newlines=True, errors='replace')
    return p.returncode, p.stdout, p.stderr


def instancias():
    out = {}
    if A['tipo'] == 'docker':
        _c, o, _e = corre(['docker', 'ps', '--format', '{{.Names}}'])
        nombres = o.split()
        for n in nombres:
            m = re.match(r'(.+)-odoo-\d+$', n)
            if not m:
                continue
            base = '/opt/%s' % m[1]
            out[m[1]] = {'dirs': [d for d in (base + '/addons',) if os.path.isdir(d)], 'conf': base + '/odoo.conf', 'odoo': n,
                         'db_cont': next((x for x in nombres if x.startswith(m[1] + '-db')), next((x for x in nombres if x.startswith('renace-odoo-db')), ''))}
        return out
    for f in sorted(glob.glob('/etc/*-server.conf')):
        n = os.path.basename(f)[:-12]
        c = dict(re.findall(r'^\s*(\w+)\s*=\s*(.*?)\s*$', open(f, errors='replace').read(), re.M))
        dirs = [d.strip() for d in c.get('addons_path', '').split(',') if d.strip() and not re.search(r'-server/(odoo/)?addons/?$|dist-packages', d)]
        out[n] = {'dirs': [d for d in dirs if os.path.isdir(d)], 'conf': f, 'puerto': c.get('http_port') or c.get('xmlrpc_port'),
                  'log': c.get('logfile'), 'db_name': c.get('db_name'), 'usuario': c.get('db_user')}
    return out


def psql(ins, db, sql):
    if A['tipo'] == 'docker':
        cmd = ['docker', 'exec', '-i', ins['db_cont'], 'sh', '-c', 'exec psql -X -q -At -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-postgres}" -d "$0"', db]
    else:
        cmd = ['sudo', '-u', 'postgres', 'psql', '-X', '-q', '-At', '-v', 'ON_ERROR_STOP=1', '-d', db]
    os.chdir('/tmp')
    return corre(cmd, sql)


def bases(n, ins):
    if ins.get('db_name') and ins['db_name'] not in ('False', 'false'):
        return [ins['db_name'].split(',')[0]]
    c, o, _e = psql(ins, 'postgres', "SELECT datname||'|'||pg_get_userbyid(datdba) FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres';")
    filas = [x.split('|') for x in o.split() if '|' in x]
    if A['tipo'] == 'docker':
        conf = open(ins['conf'], errors='replace').read() if os.path.exists(ins['conf']) else ''
        m = re.search(r'^\s*db_name\s*=\s*(\w+)', conf, re.M)
        return [m[1]] if m and m[1] != 'False' else [d for d, _u in filas]
    quien = ins.get('usuario') if ins.get('usuario') not in (None, '', 'False') else n
    return [d for d, u in filas if u == quien] or [d for d, u in filas if u.lower() == n.lower() or d.lower() == n.lower()]


def modulos(ins):
    for d in ins['dirs']:
        for m in sorted(os.listdir(d)):
            if os.path.isfile(os.path.join(d, m, '__manifest__.py')):
                yield m, os.path.join(d, m)


def archivos(ruta):
    for r, ds, fs in os.walk(ruta):
        ds[:] = sorted(x for x in ds if x not in BASURA)
        for f in sorted(fs):
            p = os.path.join(r, f)
            if not f.startswith('._') and f.endswith(('.py', '.xml', '.js', '.scss', '.css', '.csv')) and os.path.getsize(p) < 2000000:
                yield p


def a_inventario():
    out = {}
    for n, ins in instancias().items():
        x = {'puerto': ins.get('puerto'), 'modulos': {}, 'bases': [], 'instalados': []}
        for m, ruta in modulos(ins):
            try:
                man = ast.literal_eval(open(ruta + '/__manifest__.py', errors='replace').read())
            except Exception:
                man = {}
            h, lin, modelos, tiempo = hashlib.md5(), 0, set(), 0
            for p in archivos(ruta):
                s = open(p, errors='replace').read()
                h.update((os.path.relpath(p, ruta) + s).encode('utf-8', 'replace'))
                lin += s.count('\n')
                tiempo = max(tiempo, os.path.getmtime(p))
                if p.endswith('.py'):
                    modelos.update(re.findall(r'''^\s+_name\s*=\s*["']([\w.]+)''', s, re.M))
            x['modulos'][m] = {'nombre': str(man.get('name') or '')[:80], 'version': str(man.get('version') or ''), 'depende': man.get('depends') or [],
                               'lineas': lin, 'huella': h.hexdigest()[:8], 'modelos': sorted(modelos)[:40], 'tocado': int(tiempo)}
        try:
            x['bases'] = bases(n, ins)
            if x['bases']:
                _c, o, _e = psql(ins, x['bases'][0], "SELECT name FROM ir_module_module WHERE state = 'installed';")
                x['instalados'] = sorted(set(o.split()) & set(x['modulos']))
        except Exception as e:
            x['error'] = type(e).__name__
        out[n] = x
    return out


def ruta_modulo(n, m):
    ins = instancias().get(n) or {'dirs': []}
    r = next((r for x, r in modulos(ins) if x == m), None)
    if not r:
        raise ValueError('No existe el módulo %s en %s' % (m, n))
    return r


def a_archivos():
    r = ruta_modulo(A['instancia'], A['modulo'])
    return {os.path.relpath(p, r): [hashlib.md5(open(p, 'rb').read()).hexdigest()[:10], sum(1 for _ in open(p, errors='replace'))] for p in archivos(r)}


def a_leer():
    r = os.path.realpath(ruta_modulo(A['instancia'], A['modulo']))
    p = os.path.realpath(os.path.join(r, A['archivo']))
    if not p.startswith(r + os.sep) or not os.path.isfile(p):
        raise ValueError('Ese archivo no está en el módulo')
    return {'texto': tapa(open(p, errors='replace').read())}


def a_buscar():
    rx, out, corta = re.compile(A['patron'], re.I), [], False
    for n, ins in instancias().items():
        if A.get('instancia') and n != A['instancia']:
            continue
        for m, ruta in modulos(ins):
            if A.get('modulo') and m != A['modulo']:
                continue
            for p in archivos(ruta):
                for i, l in enumerate(open(p, errors='replace'), 1):
                    if rx.search(l):
                        out.append([n, m, os.path.relpath(p, ruta), i, tapa(l.strip())[:200]])
                        if len(out) >= 400:
                            return out
    return out


def a_registro():
    ins = instancias()[A['instancia']]
    if A['tipo'] == 'docker':
        _c, o, e = corre(['docker', 'logs', '--tail', '6000', ins['odoo']])
        s = o + e
    else:
        with open(ins['log'], 'rb') as f:
            f.seek(0, 2)
            f.seek(max(0, f.tell() - 6000000))
            s = f.read().decode('utf-8', 'replace')
    grupos, actual = {}, None
    for l in s.split('\n'):
        m = re.match(r'(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d),\d+ \d+ (\w+) (\S+) ([\w.]+): (.*)', l)
        if m:
            actual = None
            if m[2] in ('ERROR', 'CRITICAL') or (A.get('avisos') and m[2] == 'WARNING'):
                k = m[2] + ' ' + m[4] + ': ' + re.sub(r'\d+', '#', m[5])[:160]
                actual = grupos.setdefault(k, {'veces': 0, 'ultima': '', 'detalle': ''})
                actual['veces'] += 1
                actual['ultima'], actual['detalle'] = m[1], ''
        elif actual is not None and len(actual['detalle']) < 6000:
            actual['detalle'] += l + '\n'
    out = sorted(grupos.items(), key=lambda x: x[1]['ultima'], reverse=True)[:15]
    desde = re.search(r'\d{4}-\d\d-\d\d \d\d:\d\d:\d\d', s)
    return {'desde': desde[0] if desde else '', 'errores': [{'que': tapa(k), 'veces': v['veces'], 'ultima_utc': v['ultima'], 'detalle': tapa(v['detalle'][-900:])} for k, v in out]}


def a_salud():
    out = {}
    for n, ins in instancias().items():
        p = ins.get('puerto')
        if A['tipo'] == 'docker':
            _c, o, _e = corre(['docker', 'inspect', '-f', '{{.State.Status}} desde {{.State.StartedAt}}', ins['odoo']])
            out[n] = o.strip()[:50]
        else:
            _c, o, _e = corre(['curl', '-s', '-o', '/dev/null', '-m', '8', '-w', '%{http_code} en %{time_total}s', 'http://127.0.0.1:%s/web/login' % p])
            out[n] = 'puerto %s: %s' % (p, o if not o.startswith('000') else 'no responde')
    _c, o, _e = corre(['sh', '-c', "df -h / | awk 'NR==2{print $5\" del disco usado, quedan \"$4}'; free -m | awk '/Mem/{print $7\" MB de memoria libre de \"$2}'; cut -d' ' -f1-3 /proc/loadavg; nproc"])
    l = o.strip().split('\n')
    return {'instancias': out, 'equipo': '%s · %s · carga %s con %s núcleos' % tuple(l[:4]) if len(l) >= 4 else o}


def a_sql():
    n, ins = A['instancia'], instancias()[A['instancia']]
    db = A.get('base') or (bases(n, ins) or [''])[0]
    if not re.match(r'^[\w-]+$', db):
        raise ValueError('No encontré la base de %s' % n)
    c, o, e = psql(ins, db, "BEGIN READ ONLY; SET LOCAL statement_timeout = '15s'; SET LOCAL ROLE pg_read_all_data;\nSELECT row_to_json(q) FROM (\n%s\n) q LIMIT %d;\nROLLBACK;\n" % (A['sql'], A['limite'] + 1))
    if c:
        raise ValueError(e.strip()[:500])
    tapado = re.compile(r'pass|token|secret|clave|(?:^|_)pin(?:$|_)|barcode_login|key$|_key|privad|certific', re.I)
    filas = [json.loads(x) for x in o.split('\n') if x.startswith('{')]
    return {'base': db, 'filas': [{k: ('…' if v and tapado.search(k) else v) for k, v in f.items()} for f in filas]}


def a_ventas():
    """Lo vendido en cada Odoo entre dos fechas: caja y facturas por separado, para no sumar dos veces lo mismo."""
    d, h = A['desde'], A['hasta']
    if not all(re.match(r'^\d{4}-\d\d-\d\d$', x) for x in (d, h)):
        raise ValueError('Fechas no válidas')
    zona = "AT TIME ZONE 'UTC' AT TIME ZONE 'America/Santo_Domingo'"
    qs = {'caja': "SELECT count(*), coalesce(sum(amount_total),0) FROM pos_order WHERE state IN ('paid','done','invoiced') AND (date_order %s)::date BETWEEN '%s' AND '%s'" % (zona, d, h),
          'facturas': "SELECT count(*), coalesce(sum(amount_total_signed),0) FROM account_move WHERE move_type IN ('out_invoice','out_refund') AND state='posted' AND invoice_date BETWEEN '%s' AND '%s'" % (d, h)}
    out = {}
    for n, ins in instancias().items():
        if A.get('instancia') and A['instancia'].lower() not in n.lower():
            continue
        x = {}
        for db in (bases(n, ins) or [])[:1]:
            for k, q in qs.items():
                c, o, _e = psql(ins, db, "SET statement_timeout='12s'; BEGIN READ ONLY; %s; ROLLBACK;" % q)
                f = next((l for l in o.split('\n') if '|' in l), '') if not c else ''
                if f and f.split('|')[0] != '0':
                    x[k] = {'cantidad': int(f.split('|')[0]), 'total': float(f.split('|')[1])}
        out[n] = x
    return out


try:
    R = {'ok': globals()['a_' + A['accion']]()}
except Exception as e:
    R = {'error': '%s: %s' % (type(e).__name__, str(e)[:500])}
print('\x02' + json.dumps(R, ensure_ascii=False, default=str))
