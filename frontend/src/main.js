// === Globale Blockierung: Browser darf NIE Dateien öffnen ===
window.addEventListener("dragover", (e) => e.preventDefault());
window.addEventListener("drop", (e) => e.preventDefault());

document.addEventListener('DOMContentLoaded', () => {
    // --- License DRM ---
    const licenseOverlay = document.getElementById('license-overlay');
    const licenseInput = document.getElementById('license-key-input');
    const licenseActivateBtn = document.getElementById('license-activate-btn');
    const licenseError = document.getElementById('license-error');

    window.runtime.EventsOn("license-ok", () => {
        licenseOverlay.classList.add('hidden');
    });
    window.runtime.EventsOn("license-failed", () => {
        licenseOverlay.classList.remove('hidden');
    });

    licenseActivateBtn.addEventListener('click', async () => {
        const key = licenseInput.value.trim();
        if (!key) return;
        try {
            const valid = await window.go.main.App.VerifyLicense(key);
            if (!valid) {
                licenseError.classList.remove('hidden');
            } else {
                licenseError.classList.add('hidden');
            }
        } catch (err) {
            console.error("Fehler bei Lizenzaktivierung:", err);
            licenseError.classList.remove('hidden');
        }
    });

    licenseInput.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') licenseActivateBtn.click();
    });

    // --- DOM Referenzen ---
    const btnSelectFiles = document.getElementById('btn-select-files');
    const btnSelectFolder = document.getElementById('btn-select-folder');
    const dropZone = document.getElementById('drop-zone');
    const dataSection = document.getElementById('data-section');
    const dataCount = document.getElementById('data-count');
    const tbody = document.getElementById('invoice-tbody');
    const tableEmpty = document.getElementById('table-empty');
    const exportBtn = document.getElementById('export-btn');

    // KPI Widgets
    const kpiCount = document.getElementById('kpi-count');
    const kpiTotal = document.getElementById('kpi-total');
    const kpiTax = document.getElementById('kpi-tax');

    // Modal
    const editorModal = document.getElementById('editor-modal');
    const modalCloseBtn = document.getElementById('modal-close-btn');
    const modalSaveBtn = document.getElementById('modal-save-btn');
    const modalCancelBtn = document.getElementById('modal-cancel-btn');
    const editFilename = document.getElementById('edit-filename');
    const editSeller = document.getElementById('edit-seller');
    const editTotal = document.getElementById('edit-total');
    const editTax = document.getElementById('edit-tax');
    const rawDisplay = document.getElementById('raw-xml-display');

    // DATEV
    const datevExportBtn = document.getElementById('datev-export-btn');
    const datevStatus = document.getElementById('datev-status');

    // --- State ---
    let invoices = [];
    let editingIndex = -1;

    // --- Tab Navigation (2 Tabs: 0=Import, 1=DATEV) ---
    const navItems = document.querySelectorAll('.nav-item');
    const views = {
        0: document.getElementById('view-import'),
        1: document.getElementById('view-datev')
    };

    function switchTab(index) {
        navItems.forEach(item => item.classList.remove('active'));
        navItems[index].classList.add('active');
        Object.values(views).forEach(view => view.classList.add('hidden'));
        views[index].classList.remove('hidden');
    }

    navItems.forEach((item, index) => {
        item.addEventListener('click', () => switchTab(index));
    });

    // --- KPI Berechnung ---
    function updateKPIs() {
        kpiCount.textContent = invoices.length;

        let totalSum = 0;
        let taxSum = 0;

        invoices.forEach(inv => {
            const t = parseFloat(inv.total);
            const tx = parseFloat(inv.tax);
            if (!isNaN(t)) totalSum += t;
            if (!isNaN(tx)) taxSum += tx;
        });

        kpiTotal.textContent = totalSum.toLocaleString('de-DE', {
            minimumFractionDigits: 2,
            maximumFractionDigits: 2
        }) + ' \u20AC';

        kpiTax.textContent = taxSum.toLocaleString('de-DE', {
            minimumFractionDigits: 2,
            maximumFractionDigits: 2
        }) + ' \u20AC';
    }

    function statusBadge(inv) {
        if (inv.warn) {
            return '<span class="badge badge-warn">WARN</span>';
        }
        return '<span class="badge badge-ok">Gepr\u00FCft</span>';
    }

    // --- Table Rendering ---
    function renderTable() {
        tbody.innerHTML = '';
        if (invoices.length === 0) {
            tableEmpty.classList.remove('hidden');
            dataCount.textContent = '0 Eintr\u00E4ge geladen';
            return;
        }
        tableEmpty.classList.add('hidden');
        dataCount.textContent = invoices.length + ' Eintr\u00E4ge geladen';

        invoices.forEach((inv, idx) => {
            const tr = document.createElement('tr');
            if (inv.warn) tr.classList.add('row-warn');

            tr.innerHTML = `
                <td>${escapeText(inv.filename)}</td>
                <td>${escapeText(inv.seller)}</td>
                <td>${escapeText(inv.total)}</td>
                <td>${escapeText(inv.tax)}</td>
                <td>${statusBadge(inv)}</td>
            `;

            tr.addEventListener('click', () => openEditor(idx));
            tbody.appendChild(tr);
        });
    }

    function escapeText(str) {
        const div = document.createElement('div');
        div.textContent = str;
        return div.innerHTML;
    }

    // --- Data Loading ---
    function loadInvoices(entries) {
        if (!entries || entries.length === 0) {
            invoices = [];
        } else {
            invoices = entries;
        }
        dropZone.classList.add('hidden');
        dataSection.classList.remove('hidden');
        updateKPIs();
        renderTable();
    }

    // --- Modal Editor ---
    async function openEditor(index) {
        editingIndex = index;
        const inv = invoices[index];
        editFilename.value = inv.filename;
        editSeller.value = inv.seller;
        editTotal.value = inv.total;
        editTax.value = inv.tax;

        rawDisplay.textContent = 'Lade Rohdaten ...';
        try {
            const raw = await window.go.main.App.GetRawInvoiceContent(inv.path);
            rawDisplay.textContent = raw;
        } catch (err) {
            console.error('Fehler beim Laden der Rohdaten:', err);
            rawDisplay.textContent = 'Fehler: Rohdaten konnten nicht geladen werden.';
        }

        editorModal.classList.remove('hidden');
    }

    function closeEditor() {
        editorModal.classList.add('hidden');
        editingIndex = -1;
    }

    function saveEditor() {
        if (editingIndex < 0) return;
        const inv = invoices[editingIndex];
        inv.seller = editSeller.value.trim();
        inv.total = editTotal.value.trim();
        inv.tax = editTax.value.trim();
        // Re-check warn status after edit
        const net = parseFloat(inv.net);
        const tax = parseFloat(inv.tax);
        const total = parseFloat(inv.total);
        if (!isNaN(net) && !isNaN(tax) && !isNaN(total) && Math.abs((net + tax) - total) >= 0.009) {
            inv.warn = true;
            inv.status = 'WARN';
        } else if (!isNaN(net) && !isNaN(tax) && !isNaN(total)) {
            inv.warn = false;
            inv.status = 'OK';
        }
        updateKPIs();
        renderTable();
        closeEditor();
    }

    modalCloseBtn.addEventListener('click', closeEditor);
    modalCancelBtn.addEventListener('click', closeEditor);
    modalSaveBtn.addEventListener('click', saveEditor);

    editorModal.addEventListener('click', (e) => {
        if (e.target === editorModal) closeEditor();
    });

    // --- Excel Export ---
    exportBtn.addEventListener('click', async () => {
        if (invoices.length === 0) return;
        try {
            const result = await window.go.main.App.ExportToExcel(invoices);
            if (result.success) {
                dataCount.textContent = result.sellerName + ' \u2014 ' + result.message;
            } else {
                dataCount.textContent = result.message;
            }
        } catch (err) {
            console.error("Fehler beim Export:", err);
        }
    });

    // --- DATEV Export ---
    datevExportBtn.addEventListener('click', async () => {
        if (invoices.length === 0) {
            datevStatus.textContent = 'Keine Rechnungsdaten geladen.';
            datevStatus.classList.remove('hidden');
            return;
        }
        datevStatus.textContent = 'Exportiere ...';
        datevStatus.classList.remove('hidden');
        try {
            const result = await window.go.main.App.ExportToDATEV(invoices);
            if (result.success) {
                datevStatus.textContent = result.message + ' (' + result.totalAmount + ')';
            } else {
                datevStatus.textContent = result.message;
            }
        } catch (err) {
            console.error('Fehler beim DATEV-Export:', err);
            datevStatus.textContent = 'Export fehlgeschlagen.';
        }
    });

    // --- Reset (Neue Verarbeitung) ---
    const resetBtn = document.getElementById('reset-btn');
    resetBtn.addEventListener('click', () => {
        invoices = [];
        editingIndex = -1;
        tbody.innerHTML = '';
        dataCount.textContent = '0 Eintr\u00E4ge geladen';
        tableEmpty.classList.remove('hidden');
        dropZone.classList.remove('hidden');
        dataSection.classList.add('hidden');
        updateKPIs();
        switchTab(0);
    });

    // --- Import Actions ---
    btnSelectFiles.addEventListener('click', async () => {
        try {
            const paths = await window.go.main.App.SelectFiles();
            if (!paths || paths.length === 0) return;
            const entries = await window.go.main.App.ProcessDroppedFiles(paths);
            loadInvoices(entries);
        } catch (err) {
            console.error("Fehler bei Dateiauswahl:", err);
        }
    });

    btnSelectFolder.addEventListener('click', async () => {
        try {
            const folder = await window.go.main.App.SelectFolder();
            if (!folder) return;
            const entries = await window.go.main.App.ProcessFolder(folder);
            loadInvoices(entries);
        } catch (err) {
            console.error("Fehler bei Ordnerauswahl:", err);
        }
    });

    // === Nativer Wails File Drop (blockiert Browser-Öffnen) ===
    window.runtime.EventsOn("wails:file-drop", (x, y, paths) => {
        window.go.main.App.ProcessDroppedFiles(paths).then((entries) => {
            loadInvoices(entries);
        }).catch((err) => {
            console.error("Fehler bei Drag & Drop:", err);
        });
    });
});
