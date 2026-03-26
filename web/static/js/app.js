// Simple DMS - Minimal JavaScript

// Auto-dismiss flash messages after 5 seconds
document.addEventListener('htmx:afterSwap', function() {
    dismissFlashMessages();
});
document.addEventListener('DOMContentLoaded', function() {
    dismissFlashMessages();
});

function dismissFlashMessages() {
    document.querySelectorAll('[data-flash]').forEach(function(el) {
        setTimeout(function() {
            el.style.transition = 'opacity 0.3s';
            el.style.opacity = '0';
            setTimeout(function() { el.remove(); }, 300);
        }, 5000);
    });
}

// Markdown editor tab toggle (write/preview)
function togglePreview(btn) {
    var editor = document.getElementById('editor-pane');
    var preview = document.getElementById('preview-pane');
    var writeTab = document.getElementById('tab-write');
    var previewTab = document.getElementById('tab-preview');

    if (btn.id === 'tab-preview') {
        editor.classList.add('hidden');
        preview.classList.remove('hidden');
        writeTab.classList.remove('border-blue-500', 'text-blue-600');
        writeTab.classList.add('border-transparent', 'text-gray-500');
        previewTab.classList.add('border-blue-500', 'text-blue-600');
        previewTab.classList.remove('border-transparent', 'text-gray-500');
    } else {
        editor.classList.remove('hidden');
        preview.classList.add('hidden');
        previewTab.classList.remove('border-blue-500', 'text-blue-600');
        previewTab.classList.add('border-transparent', 'text-gray-500');
        writeTab.classList.add('border-blue-500', 'text-blue-600');
        writeTab.classList.remove('border-transparent', 'text-gray-500');
    }
}
