// since i'm a lazy fuck, a lot of it was written with gpt-6 luna
(() => {
    "use strict";

    const ROOT_ID = "seasonal-effects";
    const STORAGE_KEY = "seasonalEffectsEnabled";

    if (window.SeasonalFX) {
        window.SeasonalFX.destroy();
    }

    const root = document.getElementById(ROOT_ID);

    if (!root) {
        console.error("[SeasonalFX] Missing root element:", ROOT_ID);
        return;
    }

    const CONFIG = {
        maxDPR: 2,

        features: {
            snow: true,
            garland: true,
            fireworks: true,
            clickFireworks: true,
            rain: true,
            fireflies: true,
            leaves: true,
            hearts: true,
            petals: true
        },

        snow: {
            count: 100,
            mouseRadius: 165,
            repulsion: 850,
            verticalRepulsion: 650,
            damping: 3,
            maxVelocity: 190
        },

        fireflies: {
            count: 28,
            mouseRadius: 155,
            fleeStrength: 300,
            fleeCooldown: 90,
            damping: 0.65,
            maxSpeed: 360
        },

        rain: {
            count: 115,
            minSpeed: 550,
            maxSpeed: 950,
            wind: 100,
            length: 13,
            width: 1,
            opacity: 0.32
        },

        leaves: {
            count: 28
        },

        fireworks: {
            minInterval: 2400,
            maxInterval: 4200,

            minSparks: 26,
            maxSparks: 42,

            rocketMinSpeed: 330,
            rocketMaxSpeed: 460,

            gravity: 115,

            flightTimeMin: 1.05,
            flightTimeMax: 1.7,

            curveStrength: 95,
            curveFrequency: 2.8,
            randomWobble: 45,

            flickerStart: 2,
            flickerEnd: 23,

            clickMinSparks: 10,
            clickMaxSparks: 19,
            clickFlightTimeMin: 0.35,
            clickFlightTimeMax: 0.65,
            clickRocketSpeed: 240,
            clickExplosionSpeed: 65,

            maxRockets: 8,
            maxSparks: 500
        },

        garland: {
            height: 46,

            swags: 4,

            amplitude: 13,

            lightSpacing: 42,

            needleSpacing: 6
        }
    };

    const style = document.createElement("style");

    style.textContent = `
        #${ROOT_ID} {
            position: fixed;
            inset: 0;
            z-index: 99999;
            pointer-events: none;
            overflow: hidden;
            contain: strict;
        }

        #${ROOT_ID} canvas {
            display: block;
            width: 100%;
            height: 100%;
        }

        #${ROOT_ID} .seasonal-lights {
            position: absolute;
            top: 0;
            left: 0;
            width: 100%;
            height: ${CONFIG.garland.height}px;
            pointer-events: none;
            overflow: hidden;
        }

        #${ROOT_ID} .seasonal-garland {
            position: absolute;
            inset: 0;
            width: 100%;
            height: 100%;
            overflow: hidden;
        }

        #${ROOT_ID} .seasonal-light {
            position: absolute;
            width: 7px;
            height: 10px;
            border-radius: 45% 45% 50% 50%;
            transform: translateX(-50%);

            background:
                radial-gradient(
                    circle at 35% 30%,
                    white,
                    var(--light-color) 48%
                );

            box-shadow:
                0 0 4px 2px var(--light-color),
                0 0 9px 2px var(--light-color);

            animation:
                seasonal-blink
                var(--duration)
                infinite
                alternate;

            animation-delay: var(--delay);
            z-index: 2;
        }

        #${ROOT_ID} .seasonal-light::before {
            content: "";
            position: absolute;
            width: 4px;
            height: 3px;
            top: -2px;
            left: 1.5px;
            background: #374c26;
            border-radius: 2px 2px 0 0;
        }

        @keyframes seasonal-blink {
            from {
                opacity: .35;
                filter: brightness(.7);
            }

            to {
                opacity: 1;
                filter: brightness(1.5);
            }
        }

        @media (prefers-reduced-motion: reduce) {
            #${ROOT_ID} .seasonal-light {
                animation: none;
            }
        }
    `;

    document.head.appendChild(style);

    const canvas = document.createElement("canvas");

    const ctx = canvas.getContext("2d", {
        alpha: true
    });

    if (!ctx) {
        style.remove();
        console.error("[SeasonalFX] Canvas unavailable.");
        return;
    }

    root.appendChild(canvas);

    const reducedMotion = window.matchMedia(
        "(prefers-reduced-motion: reduce)"
    );

    let enabled = (() => {
        try {
            return localStorage.getItem(STORAGE_KEY) !== "false";
        } catch {
            return true;
        }
    })();

    let forcedEffect = null;
    let activeEffect = "none";

    let width = 0;
    let height = 0;

    let particles = [];
    let rockets = [];
    let fireworks = [];

    let lights = null;

    let animationFrame = null;
    let lastTime = 0;

    let nextFireworkAt = 0;
    let nextClickFireworkAt = 0;

    let activeFeatures = {};

    const pointer = {
        x: 0,
        y: 0,
        previousX: 0,
        previousY: 0,
        active: false,
        lastAt: 0
    };

    const random = (min, max) =>
        Math.random() * (max - min) + min;

    const choose = arr =>
        arr[Math.floor(Math.random() * arr.length)];

    const clamp = (v, min, max) =>
        Math.max(min, Math.min(max, v));

    function persistEnabled() {
        try {
            localStorage.setItem(
                STORAGE_KEY,
                String(enabled)
            );
        } catch (e) {
            console.warn("[SeasonalFX] Storage unavailable:", e);
        }
    }

    function getEasterDate(year) {
        const a = year % 19;
        const b = Math.floor(year / 100);
        const c = year % 100;
        const d = Math.floor(b / 4);
        const e = b % 4;
        const f = Math.floor((b + 8) / 25);
        const g = Math.floor((b - f + 1) / 3);
        const h = (19 * a + b - d - g + 15) % 30;
        const i = Math.floor(c / 4);
        const k = c % 4;
        const l = (32 + 2 * e + 2 * i - h - k) % 7;
        const m = Math.floor((a + 11 * h + 22 * l) / 451);

        const month = Math.floor((h + l - 7 * m + 114) / 31);
        const day = ((h + l - 7 * m + 114) % 31) + 1;

        return new Date(year, month - 1, day);
    }

    function getCalendarState() {
        const now = new Date();

        const month = now.getMonth() + 1;
        const day = now.getDate();
        const year = now.getFullYear();

        const result = {
            effect: "none",
            snow: false,
            garland: false,
            fireworks: false,
            rain: false
        };

        result.snow =
            (month === 12 && day >= 15) ||
            (month === 1 && day <= 31);

        result.garland =
            (month === 12 && day >= 15) ||
            (month === 1 && day <= 7);

        result.fireworks =
            (month === 12 && day === 31) ||
            (month === 1 && day === 1);

        result.rain =
            (month >= 3 && month <= 5) ||
            (month >= 9 && month <= 11);

        if (month === 10 && day >= 15) {
            result.effect = "halloween";
        }

        if (month === 2 && day >= 10 && day <= 16) {
            result.effect = "valentines";
        }

        const easter = getEasterDate(year);

        const easterStart = new Date(easter);
        easterStart.setDate(easter.getDate() - 2);

        const easterEnd = new Date(easter);
        easterEnd.setDate(easter.getDate() + 1);

        if (now >= easterStart && now <= easterEnd) {
            result.effect = "easter";
        }

        if (month >= 9 && month <= 11) {
            result.effect = "autumn";
        }

        return result;
    }

    function calculateFeatures() {
        const calendar = getCalendarState();

        const forced = forcedEffect !== null;

        const effect = forced
            ? forcedEffect
            : calendar.effect;

        const features = {
            snow: !forced && calendar.snow,
            garland: !forced && calendar.garland,
            fireworks: !forced && calendar.fireworks,
            rain: !forced && calendar.rain,

            fireflies: effect === "halloween",
            leaves: effect === "autumn",
            hearts: effect === "valentines",
            petals: effect === "easter"
        };

        if (forced) {
            if (effect === "christmas") {
                features.snow = true;
                features.garland = true;
            }

            if (effect === "newyear") {
                features.snow = true;
                features.garland = true;
                features.fireworks = true;
            }

            if (effect === "fireworks") {
                features.fireworks = true;
            }
        }

        for (const key of Object.keys(features)) {
            if (key in CONFIG.features) {
                features[key] =
                    features[key] && CONFIG.features[key];
            }
        }

        features.clickFireworks =
            features.fireworks &&
            CONFIG.features.clickFireworks;

        return features;
    }

    function resize() {
        const dpr = Math.min(
            window.devicePixelRatio || 1,
            CONFIG.maxDPR
        );

        width = window.innerWidth;
        height = window.innerHeight;

        canvas.width = Math.round(width * dpr);
        canvas.height = Math.round(height * dpr);

        ctx.setTransform(
            dpr, 0,
            0, dpr,
            0, 0
        );

        initParticles();

        if (enabled && activeFeatures.garland) {
            createLights();
        }
    }

    function makeParticle(type) {
        const p = {
            type,

            x: random(0, width),
            y: random(-height, height),

            vx: 0,
            vy: 0,

            size: random(1.5, 4),

            speed: random(20, 75),
            drift: random(-15, 15),

            phase: random(0, Math.PI * 2),
            pulse: random(1, 3),

            rotation: random(0, Math.PI * 2),
            rotationSpeed: random(-2, 2),

            alpha: random(.4, .9),

            lastFleeAt: 0
        };

        switch (type) {
            case "snow":
                p.size = random(1, 4);
                p.speed = random(25, 100);
                p.drift = random(-12, 12);
                break;

            case "firefly":
                p.size = random(2, 4);
                p.vx = random(-25, 25);
                p.vy = random(-25, 25);
                break;

            case "rain":
                p.x = random(-width, width);
                p.y = random(-height, height);
                p.speed = random(
                    CONFIG.rain.minSpeed,
                    CONFIG.rain.maxSpeed
                );
                p.size = random(.7, 1.3);
                break;

            case "leaf":
                p.symbol = choose(["🍂", "🍁"]);
                p.size = random(12, 20);
                p.speed = random(25, 55);
                p.drift = random(-35, 35);
                break;

            case "heart":
                p.symbol = "♥";
                p.size = random(9, 20);
                p.speed = random(12, 35);
                p.color = choose([
                    "#ff6b81",
                    "#ff9bb5",
                    "#ff3d71"
                ]);
                break;

            case "petal":
                p.symbol = "✿";
                p.size = random(10, 20);
                p.speed = random(15, 40);
                p.color = choose([
                    "#ffb7d5",
                    "#fff1a8",
                    "#b8e9c5",
                    "#c5b8ff"
                ]);
                break;
        }

        return p;
    }

    function initParticles() {
        particles = [];

        const add = (type, count) => {
            for (let i = 0; i < count; i++) {
                particles.push(makeParticle(type));
            }
        };

        if (activeFeatures.snow) {
            add("snow", CONFIG.snow.count);
        }

        if (activeFeatures.fireflies) {
            add("firefly", CONFIG.fireflies.count);
        }

        if (activeFeatures.rain) {
            add("rain", CONFIG.rain.count);
        }

        if (activeFeatures.leaves) {
            add("leaf", CONFIG.leaves.count);
        }

        if (activeFeatures.hearts) {
            add("heart", 20);
        }

        if (activeFeatures.petals) {
            add("petal", 25);
        }
    }

    function createLights() {
        removeLights();

        if (
            !enabled ||
            !activeFeatures.garland
        ) {
            return;
        }

        const ns = "http://www.w3.org/2000/svg";

        lights = document.createElement("div");
        lights.className = "seasonal-lights";

        const svg = document.createElementNS(ns, "svg");

        svg.setAttribute("class", "seasonal-garland");
        svg.setAttribute(
            "viewBox",
            `0 0 ${Math.max(width, 1)} ${CONFIG.garland.height}`
        );
        svg.setAttribute("preserveAspectRatio", "none");

        function yAt(x) {
            const t = x / Math.max(width, 1);

            return 3 + Math.abs(
                Math.sin(t * Math.PI * CONFIG.garland.swags)
            ) * CONFIG.garland.amplitude;
        }

        function addPath(d, color, thickness, opacity = 1) {
            const path = document.createElementNS(ns, "path");

            path.setAttribute("d", d);
            path.setAttribute("fill", "none");
            path.setAttribute("stroke", color);
            path.setAttribute("stroke-width", thickness);
            path.setAttribute("stroke-linecap", "round");
            path.setAttribute("stroke-linejoin", "round");
            path.setAttribute("opacity", opacity);

            svg.appendChild(path);
        }

        const samples = Math.max(100, Math.ceil(width / 3));

        let mainPath = "";

        for (let i = 0; i <= samples; i++) {
            const x = (i / samples) * width;
            const y = yAt(x);

            mainPath +=
                `${i === 0 ? "M" : "L"} ${x} ${y} `;
        }

        addPath(mainPath, "#102e18", 10, .95);
        addPath(mainPath, "#1c5129", 7, .95);
        addPath(mainPath, "#347b3d", 3, .9);
        addPath(mainPath, "#729d50", 1.2, .5);

        const needleColors = [
            "#153f22",
            "#20552c",
            "#286a36",
            "#347b3d",
            "#4c8941"
        ];

        const needlePaths = needleColors.map(() => "");

        for (
            let x = 0;
            x < width;
            x += CONFIG.garland.needleSpacing
        ) {
            const y = yAt(x);

            const before = yAt(Math.max(0, x - 2));
            const after = yAt(Math.min(width, x + 2));

            const slope = (after - before) / 4;
            const length = Math.hypot(1, slope);

            const tx = 1 / length;
            const ty = slope / length;

            const nx = -ty;
            const ny = tx;

            for (const side of [-1, 1]) {
                const len = random(6, 11);

                const dx =
                    tx * len * .65 +
                    nx * len * side * .75;

                const dy =
                    ty * len * .65 +
                    ny * len * side * .75;

                const index = Math.floor(
                    random(0, needleColors.length)
                );

                needlePaths[index] +=
                    `M ${x} ${y} l ${dx} ${dy} `;
            }
        }

        needlePaths.forEach((d, i) => {
            addPath(
                d,
                needleColors[i],
                random(1, 1.8),
                .9
            );
        });

        lights.appendChild(svg);

        const bulbColors = [
            "#ff3434",
            "#38ff72",
            "#ffe34a",
            "#45baff",
            "#ff62e5"
        ];

        const count = Math.ceil(
            width / CONFIG.garland.lightSpacing
        );

        for (let i = 0; i < count; i++) {
            const x = (i + .5) * width / count;

            const bulb = document.createElement("div");
            bulb.className = "seasonal-light";

            bulb.style.left = `${x}px`;
            bulb.style.top = `${yAt(x) + 9}px`;

            bulb.style.setProperty(
                "--light-color",
                choose(bulbColors)
            );

            bulb.style.setProperty(
                "--duration",
                random(.7, 1.8) + "s"
            );

            bulb.style.setProperty(
                "--delay",
                random(-2, 0) + "s"
            );

            lights.appendChild(bulb);
        }

        root.appendChild(lights);
    }

    function removeLights() {
        if (lights) {
            lights.remove();
            lights = null;
        }
    }

    function distanceFromSegment(px, py, x1, y1, x2, y2) {
        const dx = x2 - x1;
        const dy = y2 - y1;

        const lengthSq = dx * dx + dy * dy;

        const t = lengthSq === 0
            ? 0
            : clamp(
                ((px - x1) * dx + (py - y1) * dy) /
                lengthSq,
                0,
                1
            );

        const closestX = x1 + t * dx;
        const closestY = y1 + t * dy;

        const rx = px - closestX;
        const ry = py - closestY;

        return {
            dx: rx,
            dy: ry,
            distance: Math.hypot(rx, ry)
        };
    }

    function applySnowRepulsion(p, dt) {
        if (!pointer.active) return;

        const dx = p.x - pointer.x;
        const dy = p.y - pointer.y;

        const distance = Math.hypot(dx, dy);
        const radius = CONFIG.snow.mouseRadius;

        if (distance >= radius) return;

        let nx;
        let ny;

        if (distance < .5) {
            nx = Math.cos(p.phase);
            ny = Math.sin(p.phase);
        } else {
            nx = dx / distance;
            ny = dy / distance;
        }

        const falloff = 1 - distance / radius;
        const force = falloff * falloff;

        p.vx +=
            nx * CONFIG.snow.repulsion * force * dt;

        p.vy +=
            ny * CONFIG.snow.verticalRepulsion * force * dt;

        const speed = Math.hypot(p.vx, p.vy);
        const max = CONFIG.snow.maxVelocity;

        if (speed > max) {
            p.vx = p.vx / speed * max;
            p.vy = p.vy / speed * max;
        }
    }

    function applyFireflyFlee(
        oldX,
        oldY,
        newX,
        newY,
        distance,
        elapsed
    ) {
        if (distance < 2) return;

        const radius = CONFIG.fireflies.mouseRadius;

        const mouseSpeed =
            distance / Math.max(elapsed, 8) * 1000;

        const impulse = Math.min(
            500,
            CONFIG.fireflies.fleeStrength +
            mouseSpeed * .09
        );

        const now = performance.now();

        for (const p of particles) {
            if (p.type !== "firefly") continue;

            if (
                now - p.lastFleeAt <
                CONFIG.fireflies.fleeCooldown
            ) {
                continue;
            }

            const hit = distanceFromSegment(
                p.x,
                p.y,
                oldX,
                oldY,
                newX,
                newY
            );

            if (hit.distance >= radius) continue;

            let nx = hit.dx;
            let ny = hit.dy;

            if (hit.distance < .001) {
                nx = random(-1, 1);
                ny = random(-1, 1);
            }

            const len = Math.hypot(nx, ny) || 1;

            nx /= len;
            ny /= len;

            const falloff = 1 - hit.distance / radius;
            const force = impulse * falloff * falloff;

            p.vx += nx * force;
            p.vy += ny * force;

            p.vx += -ny * force * .12;
            p.vy += nx * force * .12;

            p.lastFleeAt = now;
        }
    }

    const fireworkColors = [
        "#ff4f81",
        "#ffd166",
        "#70e1ff",
        "#b9ff66",
        "#ffffff",
        "#c49bff",
        "#ff9f43"
    ];

    function spawnRocket(options = {}) {
        if (rockets.length >= CONFIG.fireworks.maxRockets) {
            return;
        }

        const isClick = !!options.isClick;

        const x = options.x ?? random(width * .15, width * .85);
        const startY = options.y ?? height + 5;

        const flightTime = isClick
            ? random(
                CONFIG.fireworks.clickFlightTimeMin,
                CONFIG.fireworks.clickFlightTimeMax
            )
            : random(
                CONFIG.fireworks.flightTimeMin,
                CONFIG.fireworks.flightTimeMax
            );

        const speed = isClick
            ? CONFIG.fireworks.clickRocketSpeed
            : random(
                CONFIG.fireworks.rocketMinSpeed,
                CONFIG.fireworks.rocketMaxSpeed
            );

        const targetY = isClick
            ? Math.max(30, startY - random(90, 190))
            : random(height * .16, height * .45);

        rockets.push({
            x,
            y: startY,

            startX: x,
            startY,

            vx: random(-15, 15),
            vy: -speed,

            targetY,

            flightTime,
            elapsed: 0,

            curvePhase: random(0, Math.PI * 2),
            curveFrequency: random(1.5, CONFIG.fireworks.curveFrequency),

            curveStrength: isClick
                ? CONFIG.fireworks.curveStrength * .35
                : CONFIG.fireworks.curveStrength,

            wobble: CONFIG.fireworks.randomWobble,

            color: choose(fireworkColors),

            trail: [],

            flicker: random(0, Math.PI * 2),

            isClick,

            sparkCount: isClick
                ? Math.floor(random(
                    CONFIG.fireworks.clickMinSparks,
                    CONFIG.fireworks.clickMaxSparks
                ))
                : Math.floor(random(
                    CONFIG.fireworks.minSparks,
                    CONFIG.fireworks.maxSparks
                )),

            explosionSpeed: isClick
                ? CONFIG.fireworks.clickExplosionSpeed
                : random(90, 145)
        });
    }

    function explodeRocket(rocket) {
        const count = rocket.sparkCount;
        const rotation = random(0, Math.PI * 2);

        for (let i = 0; i < count; i++) {
            if (fireworks.length >= CONFIG.fireworks.maxSparks) {
                break;
            }

            const angle =
                rotation + i / count * Math.PI * 2;

            const speed = rocket.explosionSpeed *
                random(.45, 1.15);

            const life = random(.7, 1.35);

            fireworks.push({
                x: rocket.x,
                y: rocket.y,

                prevX: rocket.x,
                prevY: rocket.y,

                vx: Math.cos(angle) * speed,
                vy: Math.sin(angle) * speed,

                gravity: CONFIG.fireworks.gravity,

                size: random(.65, 1.5),

                life,
                maxLife: life,

                color: rocket.color,

                phase: random(0, Math.PI * 2),
                twinkle: random(5, 15)
            });
        }
    }

    function updateFireworks(dt, timestamp) {
        if (!activeFeatures.fireworks) return;

        if (timestamp >= nextFireworkAt) {
            spawnRocket();

            nextFireworkAt = timestamp + random(
                CONFIG.fireworks.minInterval,
                CONFIG.fireworks.maxInterval
            );
        }

        const activeRockets = [];

        for (const r of rockets) {
            r.elapsed += dt;

            const progress = clamp(
                r.elapsed / r.flightTime,
                0,
                1
            );

            r.trail.unshift({
                x: r.x,
                y: r.y
            });

            if (r.trail.length > 12) {
                r.trail.pop();
            }

            const curve =
                Math.sin(
                    progress * Math.PI * r.curveFrequency +
                    r.curvePhase
                ) * r.curveStrength;

            const wobble =
                Math.sin(r.elapsed * 17 + r.curvePhase) *
                r.wobble *
                (r.isClick ? .25 : 1);

            const randomDrift =
                Math.sin(r.elapsed * 9 + r.curvePhase * 2) *
                r.wobble * .45;

            const desiredX =
                r.startX +
                curve * progress +
                wobble * progress +
                randomDrift * progress;

            r.x += (
                (desiredX - r.x) * 5 +
                r.vx
            ) * dt;

            r.vy += Math.sin(
                r.elapsed * 11 + r.curvePhase
            ) * 13 * dt;

            r.y += r.vy * dt;

            const flickerFrequency =
                CONFIG.fireworks.flickerStart +
                (
                    CONFIG.fireworks.flickerEnd -
                    CONFIG.fireworks.flickerStart
                ) * progress * progress;

            r.flicker += flickerFrequency * dt * Math.PI * 2;

            const flicker = (
                Math.sin(r.flicker) > -.15
            );

            r.visible = flicker;

            if (
                r.y <= r.targetY ||
                progress >= 1
            ) {
                explodeRocket(r);
                continue;
            }

            activeRockets.push(r);
        }

        rockets = activeRockets;

        const activeSparks = [];

        for (const p of fireworks) {
            p.life -= dt;

            if (p.life <= 0) continue;

            p.prevX = p.x;
            p.prevY = p.y;

            p.phase += p.twinkle * dt;

            p.vy += p.gravity * dt;

            p.vx *= Math.exp(-.32 * dt);
            p.vy *= Math.exp(-.16 * dt);

            p.x += p.vx * dt;
            p.y += p.vy * dt;

            activeSparks.push(p);
        }

        fireworks = activeSparks;
    }

    function handlePointerDown(event) {
        if (!enabled) return;
        if (!activeFeatures.clickFireworks) return;

        if (event.button !== 0) return;

        const now = performance.now();

        if (now < nextClickFireworkAt) return;

        nextClickFireworkAt = now + 180;

        spawnRocket({
            x: event.clientX,
            y: event.clientY,
            isClick: true
        });
    }

    function handlePointerMove(event) {
        const x = event.clientX;
        const y = event.clientY;

        const now = performance.now();

        if (pointer.active) {
            const oldX = pointer.x;
            const oldY = pointer.y;

            const distance = Math.hypot(
                x - oldX,
                y - oldY
            );

            const elapsed = now - pointer.lastAt;

            if (activeFeatures.fireflies) {
                applyFireflyFlee(
                    oldX,
                    oldY,
                    x,
                    y,
                    distance,
                    elapsed
                );
            }
        }

        pointer.previousX = pointer.x;
        pointer.previousY = pointer.y;

        pointer.x = x;
        pointer.y = y;

        pointer.lastAt = now;
        pointer.active = true;
    }

    function handlePointerLeave() {
        pointer.active = false;
    }

    function updateSnow(p, dt) {
        p.phase += dt * p.pulse;

        p.vx *= Math.exp(-CONFIG.snow.damping * dt);
        p.vy *= Math.exp(-CONFIG.snow.damping * dt);

        applySnowRepulsion(p, dt);

        p.x += (
            p.drift +
            Math.sin(p.phase) * 8 +
            p.vx
        ) * dt;

        p.y += (p.speed + p.vy) * dt;

        if (p.y > height + 20) {
            Object.assign(p, makeParticle("snow"));
            p.y = -20;
        }

        if (p.x < -30) p.x = width + 20;
        if (p.x > width + 30) p.x = -20;
    }

    function updateFirefly(p, dt) {
        p.phase += dt * p.pulse;

        p.vx += Math.sin(p.phase * .75) * 9 * dt;
        p.vy += Math.cos(p.phase * .9) * 7 * dt;

        p.vx *= Math.exp(-CONFIG.fireflies.damping * dt);
        p.vy *= Math.exp(-CONFIG.fireflies.damping * dt);

        const speed = Math.hypot(p.vx, p.vy);
        const maxSpeed = CONFIG.fireflies.maxSpeed;

        if (speed > maxSpeed) {
            p.vx = p.vx / speed * maxSpeed;
            p.vy = p.vy / speed * maxSpeed;
        }

        p.x += p.vx * dt;
        p.y += p.vy * dt;

        if (p.x < -30) p.x = width + 20;
        if (p.x > width + 30) p.x = -20;

        if (p.y < -30) p.y = height + 20;
        if (p.y > height + 30) p.y = -20;
    }

    function updateRain(p, dt) {
        p.x += (
            CONFIG.rain.wind +
            20
        ) * dt;

        p.y += p.speed * dt;

        if (
            p.y > height + 30 ||
            p.x > width + 30
        ) {
            Object.assign(p, makeParticle("rain"));

            p.y = random(-100, -10);
            p.x = random(-100, width);
        }
    }

    function updateSymbol(p, dt) {
        p.phase += dt * p.pulse;
        p.rotation += p.rotationSpeed * dt;

        p.x += (
            p.drift +
            Math.sin(p.phase) * 8
        ) * dt;

        p.y += p.speed * dt;

        if (p.y > height + 30) {
            Object.assign(
                p,
                makeParticle(p.type)
            );

            p.y = -20;
        }

        if (p.x < -30) p.x = width + 20;
        if (p.x > width + 30) p.x = -20;
    }

    function drawSnow(p) {
        ctx.beginPath();

        ctx.arc(
            p.x,
            p.y,
            p.size,
            0,
            Math.PI * 2
        );

        ctx.fillStyle =
            `rgba(255,255,255,${p.alpha})`;

        ctx.shadowBlur = 7;
        ctx.shadowColor = "#fff";

        ctx.fill();

        ctx.shadowBlur = 0;
    }

    function drawFirefly(p) {
        const glow =
            .3 + Math.sin(p.phase) * .35 + .35;

        ctx.beginPath();

        ctx.arc(
            p.x,
            p.y,
            p.size,
            0,
            Math.PI * 2
        );

        ctx.fillStyle =
            `rgba(190,255,105,${glow})`;

        ctx.shadowBlur = 17 * glow;
        ctx.shadowColor = "#baff62";

        ctx.fill();

        ctx.shadowBlur = 0;
    }

    function drawRain(p) {
        ctx.beginPath();

        ctx.moveTo(p.x, p.y);

        ctx.lineTo(
            p.x - CONFIG.rain.wind *
                CONFIG.rain.length /
                p.speed,
            p.y - CONFIG.rain.length
        );

        ctx.strokeStyle =
            `rgba(185,210,235,${CONFIG.rain.opacity})`;

        ctx.lineWidth = CONFIG.rain.width;
        ctx.stroke();
    }

    function drawSymbol(p) {
        ctx.save();

        ctx.translate(p.x, p.y);
        ctx.rotate(p.rotation);

        ctx.font = `${p.size}px serif`;
        ctx.globalAlpha = p.alpha;
        ctx.fillStyle = p.color || "#fff";
        ctx.textAlign = "center";

        ctx.fillText(p.symbol, 0, 0);

        ctx.restore();
    }

    function drawFireworks() {
        for (const p of fireworks) {
            const alpha = clamp(
                p.life / p.maxLife,
                0,
                1
            );

            const twinkle =
                .45 + Math.abs(Math.sin(p.phase)) * .55;

            ctx.save();

            ctx.globalAlpha = alpha * twinkle;
            ctx.strokeStyle = p.color;
            ctx.fillStyle = p.color;
            ctx.shadowColor = p.color;
            ctx.shadowBlur = 5;

            ctx.lineWidth = p.size;

            ctx.beginPath();
            ctx.moveTo(p.prevX, p.prevY);
            ctx.lineTo(p.x, p.y);
            ctx.stroke();

            ctx.beginPath();
            ctx.arc(
                p.x,
                p.y,
                p.size,
                0,
                Math.PI * 2
            );
            ctx.fill();

            ctx.restore();
        }

        for (const r of rockets) {
            if (!r.visible) continue;

            ctx.save();

            ctx.strokeStyle = r.color;
            ctx.fillStyle = r.color;
            ctx.shadowColor = r.color;
            ctx.shadowBlur = 9;

            for (
                let i = 0;
                i < r.trail.length - 1;
                i++
            ) {
                const a = r.trail[i];
                const b = r.trail[i + 1];

                ctx.globalAlpha =
                    (1 - i / r.trail.length) * .75;

                ctx.lineWidth = Math.max(
                    .4,
                    2 - i * .15
                );

                ctx.beginPath();
                ctx.moveTo(a.x, a.y);
                ctx.lineTo(b.x, b.y);
                ctx.stroke();
            }

            ctx.globalAlpha = 1;

            ctx.beginPath();
            ctx.arc(r.x, r.y, 2.2, 0, Math.PI * 2);
            ctx.fill();

            ctx.restore();
        }
    }

    function update(dt, timestamp) {
        for (const p of particles) {
            switch (p.type) {
                case "snow":
                    updateSnow(p, dt);
                    break;

                case "firefly":
                    updateFirefly(p, dt);
                    break;

                case "rain":
                    updateRain(p, dt);
                    break;

                default:
                    updateSymbol(p, dt);
                    break;
            }
        }

        updateFireworks(dt, timestamp);
    }

    function draw() {
        ctx.clearRect(0, 0, width, height);

        for (const p of particles) {
            switch (p.type) {
                case "snow":
                    drawSnow(p);
                    break;

                case "firefly":
                    drawFirefly(p);
                    break;

                case "rain":
                    drawRain(p);
                    break;

                default:
                    drawSymbol(p);
                    break;
            }
        }

        drawFireworks();
    }

    function loop(timestamp) {
        if (!enabled || reducedMotion.matches) {
            animationFrame = null;
            return;
        }

        const dt = Math.min(
            (timestamp - (lastTime || timestamp)) / 1000,
            .05
        );

        lastTime = timestamp;

        update(dt, timestamp);
        draw();

        animationFrame = requestAnimationFrame(loop);
    }

    function stop() {
        if (animationFrame !== null) {
            cancelAnimationFrame(animationFrame);
            animationFrame = null;
        }

        ctx.clearRect(0, 0, width, height);
    }

    function start() {
        if (
            !enabled ||
            reducedMotion.matches ||
            activeEffect === "none" &&
            particles.length === 0 &&
            !activeFeatures.fireworks
        ) {
            return;
        }

        if (animationFrame === null) {
            lastTime = 0;
            animationFrame = requestAnimationFrame(loop);
        }
    }

    const validEffects = [
        "christmas",
        "newyear",
        "fireworks",
        "halloween",
        "autumn",
        "valentines",
        "easter",
        "rain",
        "none"
    ];

    function activate() {
        stop();

        activeFeatures = calculateFeatures();
        activeEffect = forcedEffect ?? getCalendarState().effect;

        if (forcedEffect === "rain") {
            activeFeatures.rain = CONFIG.features.rain;
        }

        initParticles();

        rockets = [];
        fireworks = [];

        nextFireworkAt =
            performance.now() + random(500, 1400);

        if (enabled && activeFeatures.garland) {
            createLights();
        } else {
            removeLights();
        }

        ctx.clearRect(0, 0, width, height);

        console.info(
            "[SeasonalFX] Active:",
            activeEffect,
            "| Features:",
            Object.keys(activeFeatures)
                .filter(key => activeFeatures[key])
                .join(", ") || "none"
        );

        start();
    }

    function force(effect) {
        if (!validEffects.includes(effect)) {
            console.error(
                "[SeasonalFX] Unknown effect:",
                effect,
                "| Available:",
                validEffects.join(", ")
            );

            return;
        }

        forcedEffect = effect;
        activate();
    }

    function refresh() {
        activate();
    }

    function auto() {
        forcedEffect = null;
        activate();
    }

    function toggle(state) {
        enabled = state ?? !enabled;

        persistEnabled();

        if (enabled) {
            activate();
        } else {
            stop();
            removeLights();

            rockets = [];
            fireworks = [];
        }

        console.info(
            `[SeasonalFX] ${enabled ? "Enabled" : "Disabled"}`
        );

        return enabled;
    }

    function setFeature(name, state) {
        if (!(name in CONFIG.features)) {
            console.error(
                "[SeasonalFX] Unknown feature:",
                name
            );

            return;
        }

        CONFIG.features[name] = !!state;

        activate();

        console.info(
            `[SeasonalFX] ${name}:`,
            CONFIG.features[name] ? "ON" : "OFF"
        );
    }

    function toggleFeature(name) {
        if (!(name in CONFIG.features)) {
            console.error(
                "[SeasonalFX] Unknown feature:",
                name
            );

            return;
        }

        setFeature(
            name,
            !CONFIG.features[name]
        );
    }

    function handleMotionChange() {
        if (reducedMotion.matches) {
            stop();
        } else {
            start();
        }
    }

    function destroy() {
        stop();
        removeLights();

        window.removeEventListener("resize", resize);
        window.removeEventListener("pointermove", handlePointerMove);
        window.removeEventListener("pointerleave", handlePointerLeave);
        window.removeEventListener("pointerdown", handlePointerDown);

        if (reducedMotion.removeEventListener) {
            reducedMotion.removeEventListener(
                "change",
                handleMotionChange
            );
        } else {
            reducedMotion.removeListener(
                handleMotionChange
            );
        }

        style.remove();
        canvas.remove();

        delete window.SeasonalFX;
        delete window.seasonal;

        console.info("[SeasonalFX] Destroyed.");
    }
    window.SeasonalFX = {
        enable: () => toggle(true),
        disable: () => toggle(false),
        toggle,

        force,
        auto,
        refresh,

        setFeature,
        toggleFeature,

        destroy,

        config: CONFIG,

        get enabled() {
            return enabled;
        },

        get effect() {
            return activeEffect;
        },

        get features() {
            return { ...activeFeatures };
        },

        get particleCount() {
            return particles.length;
        },

        get rocketCount() {
            return rockets.length;
        },

        get fireworkSparkCount() {
            return fireworks.length;
        }
    };

    window.seasonal = {
        on: () => SeasonalFX.enable(),
        off: () => SeasonalFX.disable(),
        toggle: () => SeasonalFX.toggle(),

        force: effect => SeasonalFX.force(effect),
        auto: () => SeasonalFX.auto(),
        refresh: () => SeasonalFX.refresh(),

        feature: (name, state) =>
            SeasonalFX.setFeature(name, state),

        toggleFeature: name =>
            SeasonalFX.toggleFeature(name)
    };

    window.addEventListener("resize", resize);

    window.addEventListener(
        "pointermove",
        handlePointerMove,
        { passive: true }
    );

    window.addEventListener(
        "pointerleave",
        handlePointerLeave
    );

    window.addEventListener(
        "pointerdown",
        handlePointerDown,
        { passive: true }
    );

    if (reducedMotion.addEventListener) {
        reducedMotion.addEventListener(
            "change",
            handleMotionChange
        );
    } else {
        reducedMotion.addListener(handleMotionChange);
    }

    resize();
    activate();

    console.info(
        "[SeasonalFX] Initialized.",
        "| Effect:",
        activeEffect,
        "| Enabled:",
        enabled
    );

})();
