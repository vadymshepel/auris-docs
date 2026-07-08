document.addEventListener('DOMContentLoaded', () => {
    const licenseOverlay = document.getElementById('license-overlay');

    // License-DRM Event-Listener
    window.runtime.EventsOn("license-ok", () => {
        licenseOverlay.classList.add('hidden');
    });
    window.runtime.EventsOn("license-failed", () => {
        licenseOverlay.classList.remove('hidden');
    });

    const uploadBtn = document.getElementById('upload-btn');
    const resultCard = document.getElementById('result-card');
    const statusMsg = document.getElementById('status-msg');
    const resSeller = document.getElementById('res-seller');
    const resTotal = document.getElementById('res-total');

    // Tab-Navigation: Mapping von Nav-Index zu View-ID
    const navItems = document.querySelectorAll('.nav-item');
    const views = {
        0: document.getElementById('view-import'),
        1: document.getElementById('view-datev'),
        2: document.getElementById('view-logs')
    };

    function switchTab(index) {
        // Alle .nav-item: active entfernen
        navItems.forEach(item => item.classList.remove('active'));
        // Geklickten Tab aktivieren
        navItems[index].classList.add('active');

        // Alle Views ausblenden
        Object.values(views).forEach(view => view.classList.add('hidden'));
        // Ziel-View einblenden
        views[index].classList.remove('hidden');
    }

    navItems.forEach((item, index) => {
        item.addEventListener('click', () => switchTab(index));
    });

    function displayResult(result) {
        resultCard.classList.remove('hidden');
        statusMsg.textContent = result.message;
        
        if (result.success) {
            statusMsg.className = 'success';
            resSeller.textContent = result.sellerName;
            resTotal.textContent = result.totalAmount + " -> " + result.taxAmount;
        } else {
            statusMsg.className = 'error';
            resSeller.textContent = '-';
            resTotal.textContent = '-';
        }
    }

    // Klick auf den Button „Ordner auswählen"
    uploadBtn.addEventListener('click', async () => {
        try {
            const data = await window.go.main.App.ProcessFolder();
            displayResult(data);
        } catch (err) {
            console.error("Ошибка вызова Go метода:", err);
        }
    });

    // Nativer Drag-&-Drop-Handler von Wails
    window.runtime.EventsOn("wails:file-drop", async (x, y, paths) => {
        try {
            const data = await window.go.main.App.ProcessDroppedFiles(paths);
            displayResult(data);
        } catch (err) {
            console.error("Ошибка Drag & Drop:", err);
        }
    });
});
