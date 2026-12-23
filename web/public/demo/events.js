// The simulated journey on the island. Fixture events are applied one at a time, and the
// map and sheet follow the resulting state. Reads shared state from journey.js.
(() => {
  // How long each step stays on screen before the next event. Waiting has no entry: it needs the user.
  const dwell = { candidate_identified: 3000, investigating: 4500, discovery_established: 2600 };
  const partnerGap = 100;
  const fresh = () => ({ applied: [], ignored: [], current: null, stopped: false });
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
  let trip = fresh();
  let script = [];
  let timer = 0;
  // The walk in progress: 'out', 'back' with a discovery, or 'stopped' without one.
  let leg = '';
  let walked = [];

  /** The fixture sequence. Other plans reuse it with their own district and no tennis IDs. */
  function sequence() {
    const events = demoFixture.worldEvents;
    if (goal <= 0) return events;
    return events.map(({ id, agentId, state, location }) => ({
      id, agentId, state, intentionId: 'demo-plan-' + goal,
      location: location === 'home' ? 'home' : sites[plans[goal].site][0],
    }));
  }

  /** Pure. Applies the next expected event once and records why any other event was ignored. */
  function reduce(state, event, events) {
    const index = events.findIndex(known => known.id === event?.id
      && known.state === event.state && known.intentionId === event.intentionId);
    const reason = state.applied.includes(event?.id) ? 'duplicate'
      : index < 0 ? 'unknown'
      : state.stopped ? 'stopped'
      : index !== state.applied.length ? 'out of order' : '';
    if (reason) return { ...state, ignored: [...state.ignored, { id: event?.id ?? null, reason }] };
    return { ...state, applied: [...state.applied, event.id], current: event.state };
  }

  function apply(event) {
    if (!trip.applied.length) script = sequence();
    const next = reduce(trip, event, script);
    const changed = next.current !== trip.current;
    trip = next;
    if (changed && goal >= 0) present();
    return state();
  }
  const state = () => structuredClone(trip);
  const advance = () => apply(script[trip.applied.length]);

  function halt() {
    clearTimeout(timer);
    cancelAnimationFrame(frame);
    timer = 0;
    leg = '';
  }

  function reset() {
    halt();
    trip = fresh();
    showPartner('');
    window.setMotion?.('idle');
  }

  /** Starts the journey again from Home with the first event. */
  function replay() {
    if (!canSearch()) return state();
    reset();
    [, x, y] = sites[0];
    script = sequence();
    advance();
    advance();
    return state();
  }

  // The second click of a double click must not press the button that replaced the first one.
  const repeated = () => window.event?.type === 'click' && window.event.detail > 1;

  /** Follow starts a search. Coming home is only possible once the agent is waiting. */
  function travel(reverse) {
    if (repeated()) return;
    if (!reverse) {
      if (mode !== 'moving' && mode !== 'away') replay();
    } else if (trip.current === 'waiting_for_information') advance();
  }

  /** Shortest way along the island's paths, as a list of district numbers. */
  function route(from, to) {
    const queue = [[from]];
    const seen = new Set([from]);
    for (const way of queue) {
      const end = way.at(-1);
      if (end === to) return way;
      for (const [a, b] of paths) {
        const next = a === end ? b : b === end ? a : -1;
        if (next < 0 || seen.has(next)) continue;
        seen.add(next);
        queue.push([...way, next]);
      }
    }
    return [from, to];
  }

  function walk(kind, points) {
    halt();
    leg = kind;
    mode = 'moving';
    walked = [points[0]];
    showPartner('');
    if (atlas.hidden) return finishWalk();
    if (reducedMotion.matches) {
      timer = setTimeout(finishWalk, 2600);
      return;
    }
    window.setMotion?.('walk');
    const lengths = points.slice(1).map(([a, b], i) => Math.hypot(a - points[i][0], b - points[i][1]));
    const total = lengths.reduce((sum, length) => sum + length, 0);
    const speed = total / Math.max(1200, total * 6);
    const start = performance.now();
    const tick = now => {
      let left = Math.max(0, now - start) * speed;
      let i = 0;
      while (i < lengths.length && left >= lengths[i]) left -= lengths[i++];
      if (i >= lengths.length) return finishWalk();
      walked = points.slice(0, i + 1);
      const [a, b] = points[i], [c, d] = points[i + 1], part = left / lengths[i];
      x = a + (c - a) * part;
      y = b + (d - b) * part;
      follow();
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
  }

  /** Ends the current walk at its destination, by arriving, skipping or leaving the World. */
  function finishWalk() {
    if (!leg) return;
    const kind = leg;
    halt();
    [, x, y] = sites[kind === 'out' ? destination : 0];
    window.setMotion?.('idle');
    if (kind === 'out') {
      mode = 'away';
      if (!atlas.hidden) arrive();
    } else if (kind === 'back') {
      follow();
      feedback();
    } else {
      mode = 'home';
      // home() explains a search that privacy levels have paused.
      if (atlas.hidden) return;
      if (!canSearch()) home();
      else {
        follow();
        panel(`<small>Home · Search stopped</small><p>I stopped before I had a discovery to share, so nothing was kept. We can try again whenever you like.</p>${btn('Follow ' + esc(name), 'travel(false)')}`);
      }
    }
  }
  function finishTrip() {
    if (!repeated()) finishWalk();
  }

  /** Shows the current step. Also called when the user returns to the agent or to this tab. */
  function arrive() {
    if (trip.current === 'search_started') return advance();
    follow();
    present();
    cx = x + partnerGap / 2;
    camera();
  }

  const person = () => plans[goal].person;
  const place = () => sites[destination][0];

  /** Steps replace the sheet on their own, so keep keyboard focus where the user put it. */
  function stepPanel(label, text, actions = '') {
    if (atlas.hidden) return;
    const held = document.activeElement;
    panel(`<div id="trip" role="status"><small>Simulated journey · ${label}</small>${text.map(line => `<p>${line}</p>`).join('')}</div>${actions}`);
    if (held !== document.body && held?.isConnected && !stage.contains(held)) held.focus({ preventScroll: true });
  }
  const walkActions = (canStop) =>
    `<div class="pair trip-actions">${btn('Skip walk', 'finishTrip()', '')}${canStop ? btn(`Call ${esc(name)} home`, 'callHome()', '') : ''}</div>`;

  function present() {
    clearTimeout(timer);
    timer = 0;
    const step = trip.current;
    if (step === 'search_started') {
      stepPanel('Searching', [`I’m on my way to ${place()} to look for someone to ${plans[goal].activity} with on ${timeText()}.`], walkActions(true));
      return walk('out', route(0, destination).map(i => sites[i].slice(1, 3)));
    }
    if (step === 'discovery_ready') {
      stepPanel('Heading home', ['I’m on my way back to tell you what I found.'], walkActions(false));
      return walk('back', route(0, destination).reverse().map(i => sites[i].slice(1, 3)));
    }
    if (step === 'intention_activated' || !step) return;

    // An event can arrive while the agent is still walking there.
    const interrupted = mode === 'moving';
    halt();
    mode = 'away';
    [, x, y] = sites[destination];
    if (atlas.hidden) return;
    if (interrupted || !terrain.querySelector('.partner')) {
      cx = x + partnerGap / 2;
      cy = y;
      camera();
    }
    const stop = `<div class="pair trip-actions">${btn(`Call ${esc(name)} home`, 'callHome()', '')}</div>`;
    if (step === 'candidate_identified') {
      act('greet', 'greet');
      stepPanel(place(), [`I’ve met ${person()}’s agent. ${person()} is free on ${timeText()} too, so I’m saying hello.`], stop);
    } else if (step === 'investigating') {
      act('talk', 'talk', 'Talking');
      stepPanel('Talking', [`I’m asking ${person()}’s agent whether you two could be a good fit.`, 'Tap us on the map to see what we’ve covered.'], stop);
    } else if (step === 'waiting_for_information') {
      act('idle', 'idle', 'Paused');
      stepPanel('Waiting', [`I’ve paused to check with you. ${person()} could be a fit, but I still have open questions.`], btn('Come home and tell me', 'travel(true)'));
    } else if (step === 'discovery_established') {
      act('greet', 'greet');
      stepPanel('Found someone', [`I’ve got enough to tell you about ${person()}. I’m saying goodbye, then heading home.`]);
    }
    schedule();
  }

  function schedule() {
    if (dwell[trip.current]) timer = setTimeout(() => {
      timer = 0;
      // Hold the step while the user looks at a district, a notebook or another tab.
      if (!atlas.hidden && !$('journal').open && $('trip')) advance();
    }, dwell[trip.current]);
  }

  function act(mine, theirs, chip) {
    window.setMotion?.(mine);
    showPartner(theirs, chip);
  }

  /** Draws the other agent beside ours, and the button that opens the conversation. */
  function showPartner(action, chip = '') {
    const other = (look + 1) % looks.length;
    const left = x + partnerGap;
    window.setPartner?.(action ? { look: other, x: left, y, action } : null);
    let partner = terrain.querySelector('.partner');
    let button = $('talk');
    if (!action) partner?.remove();
    else {
      if (!partner) {
        partner = document.createElement('div');
        partner.className = 'partner';
        partner.setAttribute('aria-hidden', 'true');
        terrain.append(partner);
      }
      partner.innerHTML = pet(other, '');
      partner.style.left = left + 'px';
      partner.style.top = y + 'px';
    }
    if (!chip) return button?.remove();
    if (!button) {
      button = document.createElement('button');
      button.id = 'talk';
      button.className = 'pin';
      button.onclick = inspectTalk;
      terrain.append(button);
    }
    button.textContent = chip + ' · See details';
    button.setAttribute('aria-label', `${chip} · See details of ${name} and ${person()}’s agent`);
    button.style.left = x + partnerGap / 2 + 'px';
    button.style.top = y - 98 + 'px';
  }

  /** What the two agents are discussing, using only facts established so far. */
  function inspectTalk() {
    const waiting = trip.current === 'waiting_for_information';
    if (!waiting && trip.current !== 'investigating') return;
    const p = plans[goal];
    const known = [`You’re both free on ${timeText()}.`, ...waiting ? [p.fact] : []];
    const open = waiting
      ? [`I don’t know ${p.question}.`, `I don’t know ${p.where}.`]
      : [`Still asking what ${p.person} is looking for.`];
    const items = (list, mark, label) => list.map(item => `<li><span class="mark" aria-hidden="true">${mark}</span><span><span class="sr">${label}: </span>${item}</span></li>`).join('');
    const sheet = $('journal');
    sheet.innerHTML = `<button class="close" aria-label="Close" onclick="journal.close()">×</button><small>Simulated conversation</small>
      <h2 id="talk-title">${esc(name)} ${waiting ? 'has paused with' : 'is talking to'} ${p.person}’s agent</h2>
      <p>Finding out if you and ${p.person} could ${p.activity} together.${waiting ? ` ${esc(name)} is waiting for you before asking more.` : ''}</p>
      <ul class="talk-list">${items(known, '✓', 'Known')}${items(open, '<i></i>', 'Open')}</ul>
      <p class="talk-note">No one has been contacted.</p>
      <div class="talk-actions"><p class="talk-note">Calling ${esc(name)} home stops this search without a discovery.</p>
      <div class="pair">${btn('Back', 'journal.close()', '')}${btn(`Call ${esc(name)} home`, 'callHome()', '')}</div></div>`;
    sheet.setAttribute('aria-labelledby', 'talk-title');
    sheet.showModal();
  }

  /** Stops the search. Only a discovery that was already established comes home. */
  function callHome() {
    if (repeated()) return;
    if ($('journal').open) $('journal').close();
    if (trip.stopped || !trip.current || trip.current === 'discovery_ready') return;
    if (trip.current === 'discovery_established') return advance();
    // Retrace the path walked so far, starting from wherever the agent is now.
    const back = mode === 'moving' ? [...walked] : route(0, destination).slice(0, -1).map(i => sites[i].slice(1, 3));
    trip = { ...trip, stopped: true, current: null };
    stepPanel('Search stopped', ['The search has stopped, so I’m coming home without a discovery.'], walkActions(false));
    walk('stopped', [[x, y], ...back.reverse()]);
  }

  // Leaving the World ends a walk at once and holds the current step until the user returns.
  new MutationObserver(() => {
    if (atlas.hidden) {
      clearTimeout(timer);
      timer = 0;
      finishWalk();
    } else if (mode === 'home' && trip.current) {
      // The plan changed in another tab, so this journey is over.
      reset();
    }
  }).observe($('atlas'), { attributes: true, attributeFilter: ['hidden'] });
  $('journal').addEventListener('close', () => {
    $('journal').removeAttribute('aria-labelledby');
    if (mode === 'away' && !atlas.hidden && !timer && $('trip')) schedule();
  });

  Object.assign(window, { travel, finishTrip, arrive, inspectTalk, callHome, worldEvents: { apply, state, replay } });
})();
