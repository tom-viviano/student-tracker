// Drag an activity onto another day to move it. Anything carrying
// data-activity can be dragged; any element with data-date accepts a drop.
(function () {
  var dragged = null; // {id, from}
  var msg = document.getElementById('cal-msg');

  function clearTargets() {
    document.querySelectorAll('.drop-target').forEach(function (d) {
      d.classList.remove('drop-target');
    });
  }

  document.addEventListener('dragstart', function (e) {
    var el = e.target.closest ? e.target.closest('[data-activity]') : null;
    if (!el) return;
    var day = el.closest('[data-date]');
    dragged = { id: el.dataset.activity, from: day ? day.dataset.date : '' };
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', dragged.id);
    el.classList.add('dragging');
  });

  document.addEventListener('dragend', function () {
    dragged = null;
    clearTargets();
    document.querySelectorAll('.dragging').forEach(function (el) {
      el.classList.remove('dragging');
    });
  });

  document.querySelectorAll('[data-date]').forEach(function (day) {
    day.addEventListener('dragover', function (e) {
      if (!dragged) return;
      e.preventDefault(); // marks this cell as a valid drop target
      e.dataTransfer.dropEffect = 'move';
      if (!day.classList.contains('drop-target')) {
        clearTargets();
        day.classList.add('drop-target');
      }
    });
    day.addEventListener('drop', function (e) {
      if (!dragged) return;
      e.preventDefault();
      var move = dragged;
      clearTargets();
      if (move.from === day.dataset.date) return;
      fetch('/activities/' + encodeURIComponent(move.id) + '/date', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: 'date=' + encodeURIComponent(day.dataset.date)
      }).then(function (res) {
        if (!res.ok) throw new Error('status ' + res.status);
        // Reload with a marker so the page can say what moved where.
        var u = new URL(window.location.href);
        u.searchParams.set('moved', move.id);
        if (u.href === window.location.href) window.location.reload();
        else window.location.assign(u.href);
      }).catch(function () {
        msg.textContent = 'Could not move that activity. Reload the page and try again.';
        msg.hidden = false;
      });
    });
  });
})();
