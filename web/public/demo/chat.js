// Private scripted chat with the agent, shown in the Agent tab.
// Reads shared state from journey.js when called. Nothing here uses the network.
(() => {
  const topics = [/\btennis\b/, /\b(coffee|caf[eé]s?)\b/, /\b(sketch\w*|draw(ing)?)\b/];
  const starters = ['I want to learn tennis', 'I’d like to meet for coffee', 'I want to go sketching'];
  const requests = ['You’d like to play tennis with another beginner.', 'You’d like to meet someone over coffee.', 'You’d like a sketching buddy.'];
  const greetings = ['I’d love to help.', 'I hear you.', 'Ooh, good one.', 'Got it.', 'Let’s explore that.', 'Let’s plan it.'];
  const unsure = 'I’m not sure yet';

  const thread = [];
  let stage = 'start'; // start, when (waiting for a time), unknown, done
  let topic = -1; // The activity being discussed. -1 is the active plan's, which Intentions can change.

  const plain = text => text.toLowerCase().replaceAll('’', "'");
  const say = text => thread.push({ text });

  function findTopic(text) {
    if (/\b(hate|dislike|not interested|(don't|do not) (want|like|enjoy))\b/.test(text)) return -1;
    const found = topics.flatMap((pattern, i) => pattern.test(text) ? [i] : []);
    return found.length === 1 ? found[0] : -1;
  }

  // Returns an index into times, 'unknown', or null when the answer doesn't clearly fit one option.
  function findTime(text) {
    if (/\b(not (really |quite |too )?(sure|certain)|unsure|(don't|do not) know|dunno|no idea)\b/.test(text)) return 'unknown';
    // Exclusions, exact hours and single weekdays can't be stored faithfully, so ask again.
    if (/\b(no|not|never|can't|cannot|won't|don't|isn't|except|busy|avoid|unavailable|noon|midday|lunch\w*)\b|\d/.test(text)) return null;
    if (/\b(mon|tues?|wed(nes)?|thu(rs?)?|fri)(days?)?\b/.test(text)) return null;
    const matches = [/\b(sat|saturdays?|weekends?)\b/, /\b(weekdays?|evenings?|nights?)\b/, /\b(sun|sundays?|afternoons?)\b/]
      .flatMap((pattern, i) => pattern.test(text) ? [i] : []);
    if (matches.length !== 1 || (/\bmornings?\b/.test(text) && matches[0] !== 0)) return null;
    return matches[0];
  }

  function askTime(next) {
    topic = next;
    stage = 'when';
    say(`${greetings[voice]} ${requests[topic]} One question first: which of these times are you free?`);
  }

  function recordTime(index) {
    // A changed plan starts from Home and discards the discovery made for the old one.
    const lost = hasDiscovery() ? plans[goal].person : '';
    const removed = setPlan(topic < 0 ? goal : topic, index) && lost
      ? `I removed the ${lost} discovery because it was for the old plan. ` : '';
    stage = 'done';
    topic = -1;
    say(`Recorded. Activity: ${plans[goal].activity}. Availability: ${times[time]}. If that’s wrong, tap “Change the time”.`);
    say(!canSearch() ? `${removed}${pausedText()} You can do that in Intentions.` : mode === 'home'
      ? `${removed}Next, open the World and tap “Follow ${name}”. I’ll go to ${sites[destination][0]} and act out finding someone. It’s a simulation, so nobody is contacted.`
      : 'That’s the plan we already had, so nothing changed. Open the World to pick up where we left off.');
  }

  function recordUnknown() {
    stage = 'unknown';
    say(`That’s fine. I’ve recorded your availability as unknown, and I won’t guess a time. Your World plan hasn’t changed: ${plans[goal].activity}, ${timeText()}.`);
  }

  function reply(message) {
    const text = plain(message);
    const nextTopic = findTopic(text);
    if (stage !== 'start') {
      const answer = findTime(text);
      if (nextTopic >= 0 && nextTopic !== (topic < 0 ? goal : topic)) return askTime(nextTopic);
      if (answer === 'unknown') return recordUnknown();
      if (answer !== null) return recordTime(answer);
      if (stage !== 'done') {
        return say('I didn’t understand that as one of the times I can record, so I haven’t recorded anything. Please tap one of the choices below.');
      }
    }
    if (nextTopic >= 0) return askTime(nextTopic);
    say('I didn’t understand that as something I can help with. In this demo I can only set up three things: beginner tennis, meeting over coffee, or sketching outdoors. Tap one below or type it.');
    stage = 'start';
  }

  function options() {
    if (stage === 'start') return ['Tap to send, or type your own', starters];
    if (stage === 'when') return ['Tap one, or type your answer', [...times, unsure]];
    if (stage === 'unknown') return ['When you know, tap a time or type it', times];
    return ['What next?', ['Open the World', 'Change the time', 'Ask for something else']];
  }

  function choose(label) {
    if (label === 'Open the World') return demoNav.show('world');
    if (label === 'Ask for something else') {
      thread.push({ text: label, mine: true });
      stage = 'start';
      say('Sure. What would you like to do? Your current plan stays as it is until you confirm a new one.');
    } else if (label === 'Change the time') {
      thread.push({ text: label, mine: true });
      stage = 'when';
      topic = -1;
      say(`Which time should I record instead of ${timeText()}? Until you choose, it stays as it is.`);
    } else {
      thread.push({ text: label, mine: true });
      reply(label);
    }
    update();
    // The tapped button is gone. Keep keyboard users in the conversation.
    $('agent-chat-scroll').focus({ preventScroll: true });
  }

  function update() {
    const log = $('agent-chat-log');
    for (const { text, mine } of thread.slice(log.children.length)) {
      const row = document.createElement('p');
      row.className = mine ? 'mine' : '';
      const sender = document.createElement('span');
      sender.className = 'chat-sender';
      sender.textContent = (mine ? 'You' : name) + ': ';
      row.append(sender, text);
      log.append(row);
    }
    const [title, labels] = options();
    const group = $('agent-chat-choices');
    group.innerHTML = `<legend>${title}</legend>`;
    for (const label of labels) {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = label;
      button.addEventListener('click', () => choose(label));
      group.append(button);
    }
    // Start at the latest reply, so a short screen shows the question before its choices.
    const scroller = $('agent-chat-scroll');
    const asked = [...log.querySelectorAll('.mine')].at(-1);
    scroller.scrollTop = asked ? asked.nextElementSibling.offsetTop - 8 : 0;
  }

  window.renderAgentChat = () => {
    // Until the user replies, greet again so a new name is used.
    if (thread.length < 2) thread.length = 0;
    if (!thread.length) say(`Hi${human ? ' ' + human : ''}, I’m ${name}. Tell me something you’d like to do, and I’ll ask when you’re free.`);
    show('agent', `<div class="chat-head">${pet(look, '')}<div><small>Local demo · Scripted</small><h2>${esc(name)}</h2></div></div>
      <div id="agent-chat-scroll" role="region" aria-label="Messages and choices" tabindex="0">
        <p class="chat-note">This is a private chat with your agent. Its replies are scripted. Nobody is contacted. Messages stay on this device until you reload.</p>
        <button type="button" class="chat-settings" onclick="openCompanionSettings()">Change my name or look</button>
        <div id="agent-chat-log" role="log" aria-label="Conversation with ${esc(name)}"></div>
        <fieldset id="agent-chat-choices"></fieldset>
      </div>
      <form id="agent-chat-form"><input name="message" aria-label="Message to ${esc(name)}" placeholder="Type a message" maxlength="300" autocomplete="off" enterkeyhint="send"><button disabled>Send</button></form>`,
    () => history.back(), 'paper agent-chat');
    const form = $('agent-chat-form');
    const input = form.elements.message;
    const send = form.querySelector('button');
    input.addEventListener('input', () => { send.disabled = !input.value.trim(); });
    form.addEventListener('submit', event => {
      event.preventDefault();
      const text = input.value.trim();
      if (!text) return;
      thread.push({ text, mine: true });
      reply(text);
      input.value = '';
      send.disabled = true;
      update();
      input.focus({ preventScroll: true });
    });
    update();
  };
})();
