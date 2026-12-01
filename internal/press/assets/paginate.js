// Explicit page containers keep cover references aligned with the PDF.
// Helpers stay local so another edition can be rendered in the same browser.
(() => {
  function paginateEdition() {
    let pageNumber = 1;
    for (const article of document.querySelectorAll('template.article')) {
      updateCoverReference(article, pageNumber + 1);
      pageNumber = paginateArticle(article, pageNumber);
    }
    validateCover();
  }

  function updateCoverReference(article, pageNumber) {
    const reference = document.querySelector('[data-reference="' + article.dataset.index + '"]');
    reference.textContent = 'Página ' + pageNumber;
  }

  function paginateArticle(article, pageNumber) {
    let remaining = article.content.querySelector('.body').textContent.trim();
    let firstPage = true;
    do {
      const page = createArticlePage(article, ++pageNumber, firstPage);
      const characters = Array.from(remaining);
      const count = findPageBreak(page, characters);
      page.body.textContent = characters.slice(0, count).join('');
      remaining = characters.slice(count).join('').trimStart();
      firstPage = false;
    } while (remaining.length);
    return pageNumber;
  }

  function createArticlePage(article, pageNumber, firstPage) {
    const sheet = document.createElement('section');
    sheet.className = 'page';
    const space = document.createElement('div');
    space.className = 'space';
    const heading = article.content.querySelector('.headline').cloneNode(true);
    if (!firstPage) heading.textContent += ' (continuação)';
    space.append(heading);
    if (firstPage) space.append(article.content.querySelector('.source').cloneNode(true));
    const body = document.createElement('div');
    body.className = 'body';
    space.append(body);
    const footer = document.createElement('footer');
    footer.textContent = 'InkFeed · ' + pageNumber;
    sheet.append(space, footer);
    document.body.append(sheet);
    return { space, body };
  }

  function findPageBreak(page, characters) {
    const count = findFittingCharacterCount(page, characters);
    if (characters.length && count === 0) {
      throw new Error('Article heading leaves no room for content');
    }
    if (count < characters.length) return findWordBoundary(characters, count);
    return count;
  }

  function findFittingCharacterCount(page, characters) {
    let low = 0, high = characters.length;
    while (low < high) {
      const mid = Math.ceil((low + high) / 2);
      page.body.textContent = characters.slice(0, mid).join('');
      if (page.space.scrollHeight <= page.space.clientHeight) low = mid;
      else high = mid - 1;
    }
    return low;
  }

  // Prefer whole words, but allow unusually long words to span pages.
  function findWordBoundary(characters, count) {
    for (let index = count - 1; index > 0; index--) {
      if (/\s/.test(characters[index])) return index;
    }
    return count;
  }

  function validateCover() {
    const cover = document.querySelector('#cover .space');
    if (cover.scrollHeight > cover.clientHeight) {
      throw new Error('Cover does not fit on one page');
    }
  }

  paginateEdition();
})()
