/* Keyway Auth Stage — Optical Bokeh, Prismatic Micro-Particles & Subtle Light Filaments */
(function () {
  var canvas = document.getElementById('kw-auth-canvas');
  if (!canvas || !canvas.getContext) return;
  var ctx = canvas.getContext('2d');
  if (!ctx) return;

  var reducedMotion =
    window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  var width = 0;
  var height = 0;
  var dpr = 1;
  var rafId = 0;
  var running = false;

  var pointer = { x: -9999, y: -9999, active: false };
  var bokehs = [];
  var motes = [];

  // Curated Keyway optical glass palette (Sapphire Cobalt, Glacier Cyan, Prism Indigo, Pearl White)
  var BOKEH_COLORS = [
    [37, 99, 235],   // sapphire cobalt
    [14, 165, 233],  // glacier cyan
    [99, 102, 241],  // prism indigo
    [56, 189, 248],  // ice sky
    [255, 255, 255]  // optical highlight
  ];

  var MOTE_COLORS = [
    [29, 78, 216],
    [14, 165, 233],
    [79, 70, 229],
    [37, 99, 235],
    [255, 255, 255]
  ];

  function rand(min, max) {
    return min + Math.random() * (max - min);
  }

  function pick(arr) {
    return arr[Math.floor(Math.random() * arr.length)];
  }

  function seedScene() {
    var area = width * height;
    var isCompact = width < 640;

    // 1. Soft out-of-focus optical bokeh discs (biased gently toward upper/lower/outer framing)
    var bokehCount = isCompact ? 11 : Math.min(20, Math.max(12, Math.round(area / 75000)));
    bokehs = [];
    for (var i = 0; i < bokehCount; i++) {
      var col = BOKEH_COLORS[i % BOKEH_COLORS.length];
      var isWhite = col[0] === 255;
      var radius = isCompact ? rand(18, 52) : rand(24, 78);
      // Place most bokeh around top, bottom, and side bands so the centered card stays serene
      var x = rand(0, width);
      var y = rand(0, height);
      if (i % 3 === 0) {
        y = rand(-radius * 0.3, height * 0.28);
      } else if (i % 3 === 1) {
        y = rand(height * 0.72, height + radius * 0.3);
      }
      bokehs.push({
        x: x,
        y: y,
        r: radius,
        vx: rand(-0.14, 0.14),
        vy: rand(-0.18, -0.04),
        col: col,
        baseAlpha: isWhite ? rand(0.28, 0.52) : rand(0.10, 0.22),
        phase: rand(0, Math.PI * 2),
        speed: rand(0.008, 0.018),
        ring: Math.random() < 0.65
      });
    }

    // 2. Crisp luminous micro-particles & 4-point optical star sparkles
    var moteCount = isCompact ? 34 : Math.min(64, Math.max(38, Math.round(area / 22000)));
    motes = [];
    for (var j = 0; j < moteCount; j++) {
      var mCol = pick(MOTE_COLORS);
      var sparkle = j % 5 === 0;
      motes.push({
        x: rand(0, width),
        y: rand(0, height),
        r: sparkle ? rand(2.0, 3.2) : rand(1.1, 2.3),
        vx: rand(-0.22, 0.22),
        vy: rand(-0.34, -0.08),
        col: mCol,
        baseAlpha: sparkle ? rand(0.55, 0.88) : rand(0.28, 0.62),
        phase: rand(0, Math.PI * 2),
        speed: rand(0.018, 0.042),
        sparkle: sparkle
      });
    }
  }

  function resize() {
    width = window.innerWidth || document.documentElement.clientWidth || 1280;
    height = window.innerHeight || document.documentElement.clientHeight || 800;
    dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);
    canvas.style.width = width + 'px';
    canvas.style.height = height + 'px';
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    seedScene();
    drawFrame(0);
  }

  function drawSparkleStar(x, y, size, rgb, alpha) {
    ctx.save();
    ctx.translate(x, y);
    var arm = size * 3.4;
    var grad = ctx.createRadialGradient(0, 0, 0, 0, 0, arm);
    grad.addColorStop(0, 'rgba(255,255,255,' + Math.min(1, alpha * 1.15).toFixed(3) + ')');
    grad.addColorStop(0.35, 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',' + (alpha * 0.58).toFixed(3) + ')');
    grad.addColorStop(1, 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',0)');
    ctx.fillStyle = grad;
    ctx.beginPath();
    ctx.arc(0, 0, arm, 0, Math.PI * 2);
    ctx.fill();

    // Fine 4-point optical lens glint
    ctx.strokeStyle = 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',' + (alpha * 0.72).toFixed(3) + ')';
    ctx.lineWidth = 0.85;
    ctx.beginPath();
    ctx.moveTo(-arm * 0.9, 0);
    ctx.lineTo(arm * 0.9, 0);
    ctx.moveTo(0, -arm * 0.9);
    ctx.lineTo(0, arm * 0.9);
    ctx.stroke();

    ctx.fillStyle = 'rgba(255,255,255,' + Math.min(1, alpha + 0.15).toFixed(3) + ')';
    ctx.beginPath();
    ctx.arc(0, 0, size * 0.55, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
  }

  function drawFrame(step) {
    ctx.clearRect(0, 0, width, height);

    // Layer 1: Luminous optical bokeh orbs
    for (var i = 0; i < bokehs.length; i++) {
      var b = bokehs[i];
      if (step > 0) {
        b.phase += b.speed * step;
        b.x += b.vx * step;
        b.y += b.vy * step;
        if (b.y < -b.r * 1.4) {
          b.y = height + b.r * 1.2;
          b.x = rand(0, width);
        }
        if (b.x < -b.r * 1.4) b.x = width + b.r * 1.2;
        if (b.x > width + b.r * 1.4) b.x = -b.r * 1.2;
      }

      var pulse = 0.78 + 0.22 * Math.sin(b.phase);
      var alpha = b.baseAlpha * pulse;
      var rgb = b.col;
      var g = ctx.createRadialGradient(
        b.x - b.r * 0.22,
        b.y - b.r * 0.22,
        b.r * 0.08,
        b.x,
        b.y,
        b.r
      );
      g.addColorStop(0, 'rgba(255,255,255,' + (alpha * 1.15).toFixed(3) + ')');
      g.addColorStop(0.55, 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',' + (alpha * 0.62).toFixed(3) + ')');
      g.addColorStop(0.88, 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',' + (alpha * 0.18).toFixed(3) + ')');
      g.addColorStop(1, 'rgba(' + rgb[0] + ',' + rgb[1] + ',' + rgb[2] + ',0)');

      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(b.x, b.y, b.r, 0, Math.PI * 2);
      ctx.fill();

      // Optical specular lens edge on select bokeh orbs
      if (b.ring) {
        ctx.strokeStyle = 'rgba(255,255,255,' + (alpha * 0.78).toFixed(3) + ')';
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.arc(b.x, b.y, b.r * 0.86, 0, Math.PI * 2);
        ctx.stroke();
      }
    }

    // Layer 2: Delicate prismatic constellation threads between close motes
    var maxDist = width < 640 ? 96 : 132;
    var maxDistSq = maxDist * maxDist;

    for (var j = 0; j < motes.length; j++) {
      var m = motes[j];
      if (step > 0) {
        m.phase += m.speed * step;
        m.x += m.vx * step;
        m.y += m.vy * step;

        // Gentle magnetic drift toward desktop cursor
        if (pointer.active) {
          var pdx = pointer.x - m.x;
          var pdy = pointer.y - m.y;
          var pd2 = pdx * pdx + pdy * pdy;
          if (pd2 > 25 && pd2 < 32400) {
            var factor = 0.00018 * step;
            m.x += pdx * factor;
            m.y += pdy * factor;
          }
        }

        if (m.y < -12) {
          m.y = height + 10;
          m.x = rand(0, width);
        }
        if (m.x < -12) m.x = width + 10;
        if (m.x > width + 12) m.x = -10;
      }

      for (var k = j + 1; k < motes.length; k++) {
        var n = motes[k];
        var dx = m.x - n.x;
        var dy = m.y - n.y;
        var d2 = dx * dx + dy * dy;
        if (d2 < maxDistSq) {
          var ratio = 1 - Math.sqrt(d2) / maxDist;
          var lineAlpha = ratio * ratio * 0.22;
          if (lineAlpha > 0.015) {
            ctx.strokeStyle = 'rgba(37, 99, 235, ' + lineAlpha.toFixed(3) + ')';
            ctx.lineWidth = 0.75;
            ctx.beginPath();
            ctx.moveTo(m.x, m.y);
            ctx.lineTo(n.x, n.y);
            ctx.stroke();
          }
        }
      }

      if (pointer.active) {
        var mdx = m.x - pointer.x;
        var mdy = m.y - pointer.y;
        var md2 = mdx * mdx + mdy * mdy;
        if (md2 < 25600) {
          var pr = 1 - Math.sqrt(md2) / 160;
          ctx.strokeStyle = 'rgba(14, 165, 233, ' + (pr * 0.28).toFixed(3) + ')';
          ctx.lineWidth = 0.85;
          ctx.beginPath();
          ctx.moveTo(m.x, m.y);
          ctx.lineTo(pointer.x, pointer.y);
          ctx.stroke();
        }
      }
    }

    // Layer 3: Crisp luminous micro-particles & 4-point optical sparkles
    for (var s = 0; s < motes.length; s++) {
      var p = motes[s];
      var tw = 0.65 + 0.35 * Math.sin(p.phase);
      var pa = p.baseAlpha * tw;
      if (p.sparkle) {
        drawSparkleStar(p.x, p.y, p.r, p.col, pa);
      } else {
        ctx.fillStyle =
          'rgba(' + p.col[0] + ',' + p.col[1] + ',' + p.col[2] + ',' + pa.toFixed(3) + ')';
        ctx.beginPath();
        ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
        ctx.fill();
      }
    }
  }

  var lastTime = 0;
  function tick(ts) {
    if (!running) return;
    if (!lastTime) lastTime = ts;
    var dt = Math.min(48, ts - lastTime);
    lastTime = ts;
    drawFrame(dt / 16.67);
    rafId = window.requestAnimationFrame(tick);
  }

  function start() {
    if (reducedMotion || running) return;
    running = true;
    lastTime = 0;
    rafId = window.requestAnimationFrame(tick);
  }

  function stop() {
    running = false;
    if (rafId) {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
  }

  var resizeTimer = 0;
  window.addEventListener(
    'resize',
    function () {
      clearTimeout(resizeTimer);
      resizeTimer = setTimeout(resize, 120);
    },
    { passive: true }
  );

  window.addEventListener(
    'pointermove',
    function (e) {
      if (e.pointerType === 'mouse') {
        pointer.x = e.clientX;
        pointer.y = e.clientY;
        pointer.active = true;
      }
    },
    { passive: true }
  );

  window.addEventListener(
    'pointerleave',
    function () {
      pointer.active = false;
    },
    { passive: true }
  );

  document.addEventListener('visibilitychange', function () {
    if (document.hidden) stop();
    else start();
  });

  resize();
  start();
})();
