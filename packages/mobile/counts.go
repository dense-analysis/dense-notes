package mobile

func (c *Client) Counts() string {
	return encode(c.book.Counts())
}
