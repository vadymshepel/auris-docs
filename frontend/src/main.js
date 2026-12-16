// === Globale Blockierung: Browser darf NIE Dateien Г¶ffnen ===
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
    const selectedCount = document.getElementById('selected-count');
    const tbody = document.getElementById('invoice-tbody');
    const tableEmpty = document.getElementById('table-empty');
    const exportBtn = document.getElementById('export-btn');
    const exportSelectedBtn = document.getElementById('btn-export-selected');
    const resetStatusBtn = document.getElementById('btn-reset-status');
    const checkAll = document.getElementById('check-all');

    // Filter inputs
    const filterFilename = document.getElementById('filter-filename');
    const filterSeller = document.getElementById('filter-seller');

    // Quick-Action Buttons
    const btnAngebot = document.getElementById('btn-angebot-erstellen');
    const btnRechnung = document.getElementById('btn-rechnung-erstellen');
    const btnAusgabe = document.getElementById('btn-ausgabe-erfassen');

    // KPI Widgets
    const kpiCount = document.getElementById('kpi-count');
    const kpiTotal = document.getElementById('kpi-total');
    const kpiTax = document.getElementById('kpi-tax');

    // Modal
    const editorModal = document.getElementById('editor-modal');
    const modalCloseBtn = document.getElementById('modal-close-btn');
    const modalSaveBtn = document.getElementById('modal-save-btn');
    const modalCancelBtn = document.getElementById('modal-cancel-btn');
    const modalPdfPreviewBtn = document.getElementById('modal-pdf-preview-btn');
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
    let selectedIndices = new Set();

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

    // --- Quick-Action Handlers (Placeholder вЂ” erweiterbar) ---
    btnAngebot.addEventListener('click', () => {
        console.log('Aktion: Angebot erstellen');
    });
    btnRechnung.addEventListener('click', () => {
        console.log('Aktion: Rechnung erstellen');
    });
    btnAusgabe.addEventListener('click', () => {
        console.log('Aktion: Ausgabe erfassen');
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

    // --- E-Rechnung detection ---
    function isERechnung(inv) {
        if (inv.format === 'UBL' || inv.format === 'CII') {
            return true;
        }
        const name = (inv.filename || '').toLowerCase();
        return name.includes('ubl') || name.includes('xrechnung') || name.includes('zugferd');
    }

    // --- Status badge helpers ---
    function formatBadge(inv) {
        if (isERechnung(inv)) {
            return '<span class="badge badge-erechnung">E-Rechnung</span>';
        }
        return '';
    }

    function statusBadge(inv) {
        if (inv.status === 'FEHLER') {
            return '<span class="badge badge-error">FEHLER</span>';
        }
        if (inv.warn || inv.status === 'WARN') {
            return '<span class="badge badge-warn">WARN</span>';
        }
        return '<span class="badge badge-ok">Gepr\u00FCft</span>';
    }

    // --- Filter Logic ---
    function getFilteredInvoices() {
        const fName = (filterFilename.value || '').toLowerCase().trim();
        const fSeller = (filterSeller.value || '').toLowerCase().trim();

        if (!fName && !fSeller) return invoices;

        return invoices.filter(inv => {
            const nameMatch = !fName || (inv.filename || '').toLowerCase().includes(fName);
            const sellerMatch = !fSeller || (inv.seller || '').toLowerCase().includes(fSeller);
            return nameMatch && sellerMatch;
        });
    }

    // --- Selection helpers ---
    function updateSelectionUI() {
        const filtered = getFilteredInvoices();
        const count = selectedIndices.size;
        const total = filtered.length;

        if (count > 0) {
            selectedCount.textContent = '\u2014 ' + count + ' ausgew\u00E4hlt';
            selectedCount.classList.remove('hidden');
            exportSelectedBtn.disabled = false;
            resetStatusBtn.disabled = false;
        } else {
            selectedCount.classList.add('hidden');
            exportSelectedBtn.disabled = true;
            resetStatusBtn.disabled = true;
        }

        // Update check-all state
        if (total === 0) {
            checkAll.checked = false;
            checkAll.indeterminate = false;
        } else if (count === total) {
            checkAll.checked = true;
            checkAll.indeterminate = false;
        } else if (count > 0) {
            checkAll.checked = false;
            checkAll.indeterminate = true;
        } else {
            checkAll.checked = false;
            checkAll.indeterminate = false;
        }
    }

    checkAll.addEventListener('change', () => {
        const checked = checkAll.checked;
        const filtered = getFilteredInvoices();
        if (checked) {
            filtered.forEach(inv => selectedIndices.add(invoices.indexOf(inv)));
        } else {
            filtered.forEach(inv => selectedIndices.delete(invoices.indexOf(inv)));
        }
        renderTable();
    });

    // --- Table Rendering ---
    function renderTable() {
        tbody.innerHTML = '';
        const filtered = getFilteredInvoices();

        if (invoices.length === 0) {
            tableEmpty.classList.remove('hidden');
            dataCount.textContent = '0 Eintr\u00E4ge geladen';
            updateSelectionUI();
            return;
        }

        tableEmpty.classList.add('hidden');

        if (filtered.length === 0 && invoices.length > 0) {
            dataCount.textContent = '0 von ' + invoices.length + ' Eintr\u00E4gen (gefiltert)';
        } else if (filtered.length === invoices.length) {
            dataCount.textContent = invoices.length + ' Eintr\u00E4ge geladen';
        } else {
            dataCount.textContent = filtered.length + ' von ' + invoices.length + ' Eintr\u00E4gen (gefiltert)';
        }

        filtered.forEach((inv) => {
            const originalIdx = invoices.indexOf(inv);
            const tr = document.createElement('tr');
            tr.dataset.index = originalIdx;

            if (selectedIndices.has(originalIdx)) {
                tr.classList.add('selected');
            }
            if (inv.status === 'FEHLER') {
                tr.classList.add('row-error');
            } else if (inv.warn || inv.status === 'WARN') {
                tr.classList.add('row-warn');
            }

            const checkedAttr = selectedIndices.has(originalIdx) ? ' checked' : '';

            tr.innerHTML = `
                <td class="col-check"><input type="checkbox" class="row-checkbox" data-index="${originalIdx}"${checkedAttr}></td>
                <td class="col-filename">${escapeText(inv.filename)}</td>
                <td class="col-seller">${escapeText(inv.seller)}</td>
                <td class="col-format">${formatBadge(inv)}</td>
                <td class="col-num">${escapeText(inv.total)}</td>
                <td class="col-num">${escapeText(inv.tax)}</td>
                <td class="col-status">${statusBadge(inv)}</td>
            `;

            // Click on row opens editor (but not on checkbox)
            tr.addEventListener('click', (e) => {
                if (e.target.tagName === 'INPUT' && e.target.type === 'checkbox') return;
                openEditor(originalIdx);
            });

            // Checkbox handler
            const cb = tr.querySelector('.row-checkbox');
            cb.addEventListener('change', (e) => {
                e.stopPropagation();
                if (cb.checked) {
                    selectedIndices.add(originalIdx);
                } else {
                    selectedIndices.delete(originalIdx);
                }
                renderTable();
            });

            tbody.appendChild(tr);
        });

        updateSelectionUI();
    }

    function escapeText(str) {
        const div = document.createElement('div');
        div.textContent = str;
        return div.innerHTML;
    }

    // --- Filter event handlers (live filtering) ---
    filterFilename.addEventListener('input', () => {
        selectedIndices.clear();
        renderTable();
    });
    filterSeller.addEventListener('input', () => {
        selectedIndices.clear();
        renderTable();
    });

    // --- Data Loading ---
    function loadInvoices(entries) {
        if (!entries || entries.length === 0) {
            invoices = [];
        } else {
            invoices = entries;
        }
        selectedIndices.clear();
        filterFilename.value = '';
        filterSeller.value = '';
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

    // PDF Vorschau Button
    modalPdfPreviewBtn.addEventListener('click', async () => {
        if (editingIndex < 0) return;
        const inv = invoices[editingIndex];

        // Beispiel-Rechnungsdaten aus dem geladenen InvoiceEntry aufbauen
        const invoiceData = {
            invoiceNumber: inv.filename.replace(/\.(xml|pdf)$/i, ''),
            invoiceDate: new Date().toLocaleDateString('de-DE'),
            dueDate: new Date(Date.now() + 30 * 86400000).toLocaleDateString('de-DE'),
            senderName: 'Mustermann GmbH',
            senderStreet: 'Musterstr. 1',
            senderCity: '10115 Berlin',
            senderPhone: '+49 30 1234567',
            senderEmail: 'info@aurisdocs.de',
            recipientName: inv.seller,
            recipientAddr: 'Adresse aus XML',
            items: [
                {
                    description: 'Rechnungsposition (aus XML)',
                    quantity: '1',
                    unitPrice: inv.total,
                    totalPrice: inv.total
                }
            ],
            netTotal: inv.net,
            taxRate: '19',
            taxAmount: inv.tax,
            grossTotal: inv.total,
            iban: 'DE89 3704 0044 0532 0130 00',
            bic: 'COBADEFFXXX',
            hrb: 'HRB 123456',
            ustId: 'DE123456789'
        };

        try {
            const savedPath = await window.go.main.App.GenerateInvoicePDF(invoiceData);
            if (savedPath) {
                // PDF im System-Viewer Г¶ffnen
                window.runtime.BrowserOpenURL('file:///' + savedPath.replace(/\\/g, '/'));
            }
        } catch (err) {
            console.error('Fehler bei PDF-Erstellung:', err);
        }
    });

    editorModal.addEventListener('click', (e) => {
        if (e.target === editorModal) closeEditor();
    });

    // --- Export Selected ---
    exportSelectedBtn.addEventListener('click', async () => {
        if (selectedIndices.size === 0) return;
        const selected = invoices.filter((_, idx) => selectedIndices.has(idx));
        try {
            const result = await window.go.main.App.ExportToExcel(selected);
            if (result.success) {
                dataCount.textContent = result.sellerName + ' \u2014 ' + result.message;
            } else {
                dataCount.textContent = result.message;
            }
        } catch (err) {
            console.error("Fehler beim Export:", err);
        }
    });

    // --- Status zurГјcksetzen ---
    resetStatusBtn.addEventListener('click', () => {
        if (selectedIndices.size === 0) return;
        selectedIndices.forEach(idx => {
            invoices[idx].warn = false;
            invoices[idx].status = 'OK';
        });
        selectedIndices.clear();
        updateKPIs();
        renderTable();
    });

    // --- Excel Export (Alle) ---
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
        selectedIndices.clear();
        editingIndex = -1;
        filterFilename.value = '';
        filterSeller.value = '';
        tbody.innerHTML = '';
        dataCount.textContent = '0 Eintr\u00E4ge geladen';
        selectedCount.classList.add('hidden');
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

    // === Nativer Wails File Drop (blockiert Browser-Г–ffnen) ===
    window.runtime.EventsOn("wails:file-drop", (x, y, paths) => {
        window.go.main.App.ProcessDroppedFiles(paths).then((entries) => {
            loadInvoices(entries);
        }).catch((err) => {
            console.error("Fehler bei Drag & Drop:", err);
        });
    });
});

