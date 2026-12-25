'use strict';
'require view';

return view.extend({
	render: function() {
		var host = window.location.hostname;
		var port = window.location.port;
		var octets = host.split('.');
		var ipv4 = octets.length === 4 && octets.every(function(part) {
			return /^\d{1,3}$/.test(part) && Number(part) <= 255;
		});
		var title = E('h2', {}, _('Doona'));

		if (!ipv4 || window.location.protocol !== 'http:' || (port !== '' && port !== '80')) {
			return E('div', {}, [
				title,
				E('p', { 'class': 'alert-message warning' },
					_('To open Doona, access LuCI at the IPv4 address of your router over HTTP on port 80.'))
			]);
		}

		return E('div', {}, [
			title,
			E('p', {}, _('Doona opens in a new tab on this router using HTTP port 9527.')),
			E('a', {
				'class': 'btn cbi-button cbi-button-action',
				'href': 'http://' + host + ':9527/',
				'target': '_blank',
				'rel': 'noopener noreferrer'
			}, _('Open Doona'))
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
