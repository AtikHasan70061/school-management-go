window.schoolApi = {
  async request(path, options) {
    if (window.location.protocol === 'file:') {
      throw new Error('This page was opened directly from a file. Start the Go server, then open http://127.0.0.1:8080 instead.');
    }

    const requestOptions = Object.assign({ credentials: 'same-origin' }, options || {});
    requestOptions.headers = Object.assign(
      { Accept: 'application/json' },
      requestOptions.headers || {}
    );
    if (requestOptions.body && typeof requestOptions.body !== 'string') {
      requestOptions.headers['Content-Type'] = 'application/json';
      requestOptions.body = JSON.stringify(requestOptions.body);
    }

    let response;
    try {
      response = await fetch(path, requestOptions);
    } catch (error) {
      if (error instanceof TypeError) {
        throw new Error('Cannot reach the Go server from this page. Start it with "go run ." and open the Go server URL, not a local file or Live Server URL.');
      }
      throw error;
    }
    const text = await response.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        throw new Error('The server returned an invalid response.');
      }
    }
    if (!response.ok) {
      const error = new Error(data && data.error ? data.error : `Request failed (${response.status}).`);
      error.status = response.status;
      throw error;
    }
    return data;
  },

  escapeHTML(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, function (character) {
      return {
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;'
      }[character];
    });
  }
};
