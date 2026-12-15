(function () {
  document.querySelectorAll("textarea[data-counter]").forEach(function (el) {
    var field = el.closest(".knowledge-field");
    var output = field ? field.querySelector("[data-counter-output]") : null;
    var warning = field ? field.querySelector("[data-counter-warning]") : null;
    function update() {
      var count = el.value.length;
      if (output) output.textContent = count + " characters";
      if (warning) warning.hidden = count <= 8000;
    }
    el.addEventListener("input", update);
    update();
  });

  document.querySelectorAll("button[data-copy]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var value = btn.getAttribute("data-copy") || "";
      if (navigator.clipboard) navigator.clipboard.writeText(value);
      var previous = btn.textContent;
      btn.textContent = "Copied";
      btn.classList.add("copy-status");
      setTimeout(function () {
        btn.textContent = previous;
        btn.classList.remove("copy-status");
      }, 1500);
    });
  });
})();
